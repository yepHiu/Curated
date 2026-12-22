package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"curated-backend/internal/contracts"
	"github.com/google/uuid"
)

var (
	ErrLibraryOverlap  = errors.New("library directories overlap")
	ErrLibraryConflict = errors.New("library is in use, has indexed files, or its name already exists")
	ErrLibraryInvalid  = errors.New("invalid library settings or unavailable directory")
)

// Resolve existing parents too, so a missing child under an alias cannot
// bypass the overlap check. An offline legacy root keeps its original path.
func canonicalRoot(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	parent := path
	for {
		resolved, err := filepath.EvalSymlinks(parent)
		if err == nil {
			suffix, err := filepath.Rel(parent, path)
			if err != nil {
				return "", err
			}
			return filepath.Join(resolved, suffix), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(parent) == parent {
			return path, nil
		}
		parent = filepath.Dir(parent)
	}
}

func rootsOverlap(a, b string) bool { return pathHasLibraryRoot(a, b) || pathHasLibraryRoot(b, a) }

// Registration checks other media types only. Scans and upgrades retain
// their legacy rules, even when an older installation shared a directory.
func checkMediaDirectory(ctx context.Context, tx *sql.Tx, path, kind string) error {
	if err := checkReservedRoots(ctx, tx, []string{path}); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT path FROM library_paths WHERE ? <> 'video'
        UNION ALL SELECT path FROM comic_library_paths WHERE ? <> 'comic'
        UNION ALL SELECT path FROM photo_library_paths WHERE ? <> 'photo'`, kind, kind, kind)
	if err != nil {
		return err
	}
	defer rows.Close()
	candidate, err := canonicalRoot(path)
	if err != nil {
		return err
	}
	for rows.Next() {
		var other string
		if err := rows.Scan(&other); err != nil {
			return err
		}
		resolved, err := canonicalRoot(other)
		if err != nil {
			return err
		}
		if rootsOverlap(path, other) || rootsOverlap(candidate, resolved) {
			return ErrLibraryOverlap
		}
	}
	return rows.Err()
}

func checkReservedRoots(ctx context.Context, q libraryPathStringsQueryer, paths []string) error {
	rows, err := q.QueryContext(ctx, `SELECT path FROM local_movie_roots`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var candidates []string
	for rows.Next() {
		var root string
		if err := rows.Scan(&root); err != nil {
			return err
		}
		if candidates == nil {
			for _, path := range paths {
				resolved, err := canonicalRoot(path)
				if err != nil {
					return err
				}
				candidates = append(candidates, resolved, filepath.Clean(path))
			}
		}
		for _, path := range candidates {
			if rootsOverlap(root, path) {
				return ErrLibraryOverlap
			}
		}
	}
	return rows.Err()
}

func (s *SQLiteStore) CheckLegacyPaths(ctx context.Context, paths []string) error {
	return checkReservedRoots(ctx, s.db, paths)
}

// Keep an explicit scan of an unconfigured path from racing library creation.
func (s *SQLiteStore) ReserveLegacyScan() func() { s.scanRootsMu.RLock(); return s.scanRootsMu.RUnlock }

func validateLocalRoots(ctx context.Context, tx *sql.Tx, id string, roots []string) error {
	for i, path := range roots {
		if !filepath.IsAbs(path) {
			return ErrLibraryInvalid
		}
		canonical, err := canonicalRoot(path)
		if err != nil {
			return ErrLibraryInvalid
		}
		info, err := os.Stat(canonical)
		if os.IsNotExist(err) && canonical == path && id != "" {
			// Keep a known disconnected drive while adding its replacement.
			var known bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM local_movie_roots WHERE library_id=? AND path=?)`, id, path).Scan(&known); err != nil {
				return err
			}
			if !known {
				return ErrLibraryInvalid
			}
		} else if err != nil || !info.IsDir() {
			return ErrLibraryInvalid
		}
		for _, prior := range roots[:i] {
			if rootsOverlap(prior, canonical) {
				return ErrLibraryOverlap
			}
		}
		roots[i] = canonical
	}
	rows, err := tx.QueryContext(ctx, `SELECT path FROM local_movie_roots WHERE library_id<>? UNION ALL SELECT path FROM library_paths UNION ALL SELECT path FROM comic_library_paths UNION ALL SELECT path FROM photo_library_paths UNION ALL SELECT target_root FROM movie_import_upload_sessions WHERE state IN ('uploading','committing')`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var existing string
		if err := rows.Scan(&existing); err != nil {
			return err
		}
		canonical, err := canonicalRoot(existing)
		if err != nil {
			return ErrLibraryInvalid
		}
		for _, root := range roots {
			if rootsOverlap(root, existing) || rootsOverlap(root, canonical) {
				return ErrLibraryOverlap
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	// Explicit legacy scans may have indexed media outside the configured roots.
	files, err := tx.QueryContext(ctx, `SELECT location FROM movie_files`)
	if err != nil {
		return err
	}
	defer files.Close()
	for files.Next() {
		var path string
		if err := files.Scan(&path); err != nil {
			return err
		}
		for _, root := range roots {
			if pathHasLibraryRoot(path, root) {
				return ErrLibraryOverlap
			}
		}
	}
	return files.Err()
}

func validVideoCategory(category string) bool {
	return category == "video" || category == "anime" || category == "series"
}

// A new library is identified by an empty id. PUT replaces the configuration
// atomically. Roots containing indexed files cannot be dropped implicitly.
func (s *SQLiteStore) SaveLocalLibrary(ctx context.Context, id string, input contracts.LocalLibraryInput) (string, error) {
	if !s.scanRootsMu.TryLock() {
		return "", ErrLibraryConflict
	}
	defer s.scanRootsMu.Unlock()
	if input.Category != "" && !validVideoCategory(input.Category) {
		return "", ErrLibraryInvalid
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 256 || len(input.Roots) == 0 || len(input.Roots) > 64 || (input.Profile != "filename" && input.Profile != "title-year") {
		return "", ErrLibraryInvalid
	}
	roots := append([]string(nil), input.Roots...)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// An unchanged set of roots must allow revocation even if a disk is offline.
	var unchanged bool
	if id != "" {
		rows, err := tx.QueryContext(ctx, `SELECT path FROM local_movie_roots WHERE library_id=? AND (
 (NOT ? AND library_id IN (SELECT library_id FROM local_nfo_grants)) OR
 (NOT ? AND library_id IN (SELECT library_id FROM local_sidecar_grants)) OR
 (NOT ? AND library_id IN (SELECT library_id FROM local_wikidata_grants))) ORDER BY path`, id, input.ReadNFO, input.ReadSidecars, input.AllowWikidata)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var existing []string
		for rows.Next() {
			var path string
			if err := rows.Scan(&path); err != nil {
				return "", err
			}
			existing = append(existing, path)
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		slices.Sort(roots)
		unchanged = slices.Equal(existing, roots)
	}
	if !unchanged {
		if err = validateLocalRoots(ctx, tx, id, roots); err != nil {
			return "", err
		}
	}
	if id == "" {
		id = uuid.NewString()
		_, err = tx.ExecContext(ctx, `INSERT INTO local_movie_libraries(id,name,profile,auto_scan) VALUES(?,?,?,?)`, id, input.Name, input.Profile, input.AutoScan)
	} else {
		var result sql.Result
		result, err = tx.ExecContext(ctx, `UPDATE local_movie_libraries SET name=?,profile=?,auto_scan=?,revision=revision+1 WHERE id=?`, input.Name, input.Profile, input.AutoScan, id)
		if err == nil {
			if n, _ := result.RowsAffected(); n == 0 {
				return "", sql.ErrNoRows
			}
		}
	}
	if isSQLiteUniqueConstraint(err) {
		return "", ErrLibraryConflict
	}
	if err != nil {
		return "", err
	}
	// Omission by older clients must not reset the selected category.
	if input.Category != "" {
		if _, err = tx.ExecContext(ctx, `INSERT INTO local_source_categories(library_id,category) VALUES(?,?)
            ON CONFLICT(library_id) DO UPDATE SET category=excluded.category`, id, input.Category); err != nil {
			return "", err
		}
	}
	if input.ReadNFO {
		_, err = tx.ExecContext(ctx, `INSERT INTO local_nfo_grants(library_id) VALUES(?) ON CONFLICT DO NOTHING`, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM local_nfo_grants WHERE library_id=?`, id)
	}
	if err != nil {
		return "", err
	}
	if input.ReadSidecars {
		_, err = tx.ExecContext(ctx, `INSERT INTO local_sidecar_grants(library_id) VALUES(?) ON CONFLICT DO NOTHING`, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM local_sidecar_grants WHERE library_id=?`, id)
	}
	if err != nil {
		return "", err
	}
	if input.AllowWikidata {
		_, err = tx.ExecContext(ctx, `INSERT INTO local_wikidata_grants(library_id) VALUES(?) ON CONFLICT DO NOTHING`, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM local_wikidata_grants WHERE library_id=?`, id)
	}
	if err != nil {
		return "", err
	}
	args := []any{id}
	for _, root := range roots {
		args = append(args, root)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(roots)), ",")
	if _, err = tx.ExecContext(ctx, `DELETE FROM local_movie_roots WHERE library_id=? AND path NOT IN (`+placeholders+`)`, args...); err != nil {
		return "", ErrLibraryConflict
	}
	for _, path := range roots {
		if _, err = tx.ExecContext(ctx, `INSERT INTO local_movie_roots(library_id,path) VALUES(?,?) ON CONFLICT(library_id,path) DO NOTHING`, id, path); err != nil {
			return "", err
		}
	}
	for path, category := range input.RootCategories {
		if !slices.Contains(roots, path) || !validVideoCategory(category) {
			return "", ErrLibraryInvalid
		}
		if category == input.Category {
			_, err = tx.ExecContext(ctx, `DELETE FROM local_root_categories WHERE root_id=(SELECT id FROM local_root_ids WHERE path=?)`, path)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO local_root_categories(root_id,category)
                SELECT id,? FROM local_root_ids WHERE path=? ON CONFLICT(root_id) DO UPDATE SET category=excluded.category`, category, path)
		}
		if err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

func (s *SQLiteStore) DeleteLocalLibrary(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM local_movie_libraries WHERE id=? AND NOT EXISTS(SELECT 1 FROM local_movies WHERE library_id=?)`, id, id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrLibraryConflict
	}
	return nil
}

func (s *SQLiteStore) LocalLibraries(ctx context.Context) ([]contracts.LocalLibrary, error) {
	rows, err := s.db.QueryContext(ctx, `
        SELECT l.id,l.name,coalesce(c.category,'video'),l.profile,l.auto_scan,l.revision,r.path,coalesce(rc.category,''),
               EXISTS(SELECT 1 FROM local_nfo_grants g WHERE g.library_id=l.id),
               EXISTS(SELECT 1 FROM local_sidecar_grants g WHERE g.library_id=l.id),
               EXISTS(SELECT 1 FROM local_wikidata_grants g WHERE g.library_id=l.id),
               (SELECT count(*) FROM local_movies m WHERE m.library_id=l.id)
        FROM local_movie_libraries l
        JOIN local_movie_roots r ON r.library_id=l.id
        LEFT JOIN local_source_categories c ON c.library_id=l.id
        LEFT JOIN local_root_ids ri ON ri.path=r.path
        LEFT JOIN local_root_categories rc ON rc.root_id=ri.id
        ORDER BY l.name,l.id,r.path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []contracts.LocalLibrary{}
	for rows.Next() {
		var item contracts.LocalLibrary
		var root, category string
		if err := rows.Scan(&item.ID, &item.Name, &item.Category, &item.Profile, &item.AutoScan, &item.Revision, &root, &category, &item.ReadNFO, &item.ReadSidecars, &item.AllowWikidata, &item.Total); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != item.ID {
			out = append(out, item)
		}
		last := &out[len(out)-1]
		last.Roots = append(last.Roots, root)
		if category != "" {
			if last.RootCategories == nil {
				last.RootCategories = map[string]string{}
			}
			last.RootCategories[root] = category
		}
	}
	return out, rows.Err()
}

func (s *SQLiteStore) LocalRevisionCurrent(ctx context.Context, id string, revision int64) (bool, error) {
	var current bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM local_movie_libraries WHERE id=? AND revision=?)`, id, revision).Scan(&current)
	return current, err
}
