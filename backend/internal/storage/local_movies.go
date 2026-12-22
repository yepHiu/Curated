package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"curated-backend/internal/contracts"
	"github.com/google/uuid"
)

// ErrLocalReplacement reports a committed partial scan. The original binding
// remains intact until the original file returns or the owner relinks it.
var ErrLocalReplacement = errors.New("skipped replaced media with user data")

type LocalNFO struct {
	Title, ExternalID string
	Year              int
}

type LocalIndexEntry struct {
	Poster, Subtitle                   string
	NFO                                LocalNFO
	Root, RelativePath, Title, FileKey string
	Year                               int
}

// Discard results collected against stale settings. A rescan never prunes
// absent media and only replaces metadata derived from approved sources.
func (s *SQLiteStore) IndexLocalMovies(ctx context.Context, library contracts.LocalLibrary, entries []LocalIndexEntry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var revision int64
	if err = tx.QueryRowContext(ctx, `SELECT revision FROM local_movie_libraries WHERE id=?`, library.ID).Scan(&revision); err != nil {
		return err
	}
	if revision != library.Revision {
		return ErrLibraryConflict
	}
	result := reconcileLocalFiles(ctx, tx, library, entries)
	if result != nil && !errors.Is(result, ErrLocalReplacement) {
		return result
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return result
}

type localPath struct{ root, rel string }
type localBinding struct {
	id, key string
	path    localPath
}

// Work from both complete snapshots. A matching name, year, or external ID
// never joins two videos. Ambiguous hard links and offline rows stay separate.
func reconcileLocalFiles(ctx context.Context, tx *sql.Tx, lib contracts.LocalLibrary, entries []LocalIndexEntry) error {
	library, readNFO, online := lib.ID, lib.ReadNFO, lib.Roots
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.root,m.relative_path,COALESCE(f.file_key,'')
 FROM local_movies m LEFT JOIN local_file_identity f ON f.movie_id=m.id WHERE m.library_id=?`, library)
	if err != nil {
		return err
	}
	defer rows.Close()
	previous := map[localPath]localBinding{}
	unique := map[string]localBinding{}
	for rows.Next() {
		var old localBinding
		if err := rows.Scan(&old.id, &old.path.root, &old.path.rel, &old.key); err != nil {
			return err
		}
		previous[old.path] = old
		if _, exists := unique[old.key]; exists {
			unique[old.key] = localBinding{}
		} else {
			unique[old.key] = old
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	frequency := map[string]int{}
	for _, e := range entries {
		frequency[e.FileKey]++
	}
	// Reserve all moves first. Temporary names are database-only, never
	// committed, and allow filename swaps without depending on walk order.
	moves := map[localPath]localBinding{}
	for _, e := range entries {
		old := unique[e.FileKey]
		path := localPath{e.Root, e.RelativePath}
		if e.FileKey == "" || old.id == "" || frequency[e.FileKey] != 1 || old.path == path || (len(online) > 0 && !slices.Contains(online, old.path.root)) {
			continue
		}
		moves[path] = old
		delete(previous, old.path)
		if _, err := tx.ExecContext(ctx, `UPDATE local_movies SET relative_path=? WHERE id=? AND library_id=?`, uuid.NewString(), old.id, library); err != nil {
			return err
		}
	}
	for path, old := range moves {
		// Preserve an offline record if its path is now occupied by a move.
		if _, occupied := previous[path]; occupied {
			return ErrLibraryConflict
		}
		if _, err := tx.ExecContext(ctx, `UPDATE local_movies SET root=?,relative_path=? WHERE id=? AND library_id=?`, path.root, path.rel, old.id, library); err != nil {
			return err
		}
		previous[path] = old
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO local_movies(id,library_id,root,relative_path,title,year) VALUES(?,?,?,?,?,?)
 ON CONFLICT(library_id,root,relative_path) DO UPDATE SET title=excluded.title,year=excluded.year
 WHERE local_movies.title<>excluded.title OR local_movies.year<>excluded.year`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	var skipped error
	for _, e := range entries {
		if !filepath.IsLocal(e.RelativePath) || !contracts.IsSupportedVideoExtension(filepath.Ext(e.RelativePath)) {
			return ErrLibraryInvalid
		}
		binding := previous[localPath{e.Root, e.RelativePath}]
		if binding.key != "" && binding.key != e.FileKey {
			if e.FileKey == "" {
				skipped = ErrLocalReplacement
				continue
			}
			// A partial copy can change repeatedly during watch scans. Retire
			// only untouched scan results and invalidate their old URLs.
			result, err := tx.ExecContext(ctx, `DELETE FROM local_movies AS t WHERE id=? AND library_id=? AND `+untouchedLocalMovie, binding.id, library)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n == 0 {
				skipped = ErrLocalReplacement
				continue
			}
			binding = localBinding{}
		}
		if binding.id == "" {
			binding.id = uuid.NewString()
		}
		if _, err := stmt.ExecContext(ctx, binding.id, library, e.Root, e.RelativePath, e.Title, e.Year); err != nil {
			return err
		}
		if readNFO && e.NFO != (LocalNFO{}) {
			_, err = tx.ExecContext(ctx, `INSERT INTO local_nfo_metadata(movie_id,library_id,title,year,external_id) VALUES(?,?,?,?,?)
 ON CONFLICT(movie_id) DO UPDATE SET title=excluded.title,year=excluded.year,external_id=excluded.external_id
 WHERE title<>excluded.title OR year<>excluded.year OR external_id<>excluded.external_id`, binding.id, library, e.NFO.Title, e.NFO.Year, e.NFO.ExternalID)
		} else if readNFO {
			_, err = tx.ExecContext(ctx, `DELETE FROM local_nfo_metadata WHERE movie_id=?`, binding.id)
		}
		if err != nil {
			return err
		}
		if lib.ReadSidecars {
			if e.Poster == "" && e.Subtitle == "" {
				_, err = tx.ExecContext(ctx, `DELETE FROM local_sidecars WHERE movie_id=?`, binding.id)
			} else {
				_, err = tx.ExecContext(ctx, `INSERT INTO local_sidecars(movie_id,library_id,poster,subtitle) VALUES(?,?,?,?)
 ON CONFLICT(movie_id) DO UPDATE SET poster=excluded.poster,subtitle=excluded.subtitle
 WHERE poster<>excluded.poster OR subtitle<>excluded.subtitle`, binding.id, library, e.Poster, e.Subtitle)
			}
			if err != nil {
				return err
			}
		}
		if binding.key == e.FileKey {
			continue
		}
		if e.FileKey == "" {
			_, err = tx.ExecContext(ctx, `DELETE FROM local_file_identity WHERE movie_id=?`, binding.id)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO local_file_identity(movie_id,file_key) VALUES(?,?) ON CONFLICT(movie_id) DO UPDATE SET file_key=excluded.file_key`, binding.id, e.FileKey)
		}
		if err != nil {
			return err
		}
	}
	return skipped
}

const localMovieFields = `id,library_id,title,year,favorite,rating,position_sec,duration_sec,external_id,has_nfo,
 has_poster,has_subtitle,allow_wikidata,wikidata_id,wikidata_title,wikidata_description`

func readLocalMovie(row interface{ Scan(...any) error }) (contracts.LocalMovie, error) {
	var m contracts.LocalMovie
	err := row.Scan(&m.ID, &m.LibraryID, &m.Title, &m.Year, &m.Favorite, &m.Rating, &m.Position, &m.Duration, &m.ExternalID, &m.HasNFO, &m.HasPoster, &m.HasSubtitle, &m.AllowWikidata, &m.WikidataID, &m.WikidataTitle, &m.WikidataDescription)
	return m, err
}

func (s *SQLiteStore) LocalMovies(ctx context.Context, id, query string, limit, offset int) ([]contracts.LocalMovie, int, error) {
	return s.BrowseLocalMovies(ctx, &id, query, "", "", limit, offset)
}

// Only the host collection endpoint passes nil. An unknown library never
// broadens the selection, and legacy rows are outside this catalog entirely.
func (s *SQLiteStore) BrowseLocalMovies(ctx context.Context, library *string, query, view, viewID string, limit, offset int) ([]contracts.LocalMovie, int, error) {
	if limit < 1 || limit > 200 || offset < 0 {
		return nil, 0, ErrLibraryInvalid
	}
	filter := ` FROM local_movie_catalog WHERE (instr(lower(title),lower(?))>0 OR instr(lower(external_id),lower(?))>0 OR instr(lower(wikidata_id),lower(?))>0 OR instr(lower(wikidata_title),lower(?))>0)`
	args := []any{query, query, query, query}
	if viewID != "" {
		filter += ` AND id IN (SELECT m.id FROM local_movies m JOIN local_root_ids r ON r.path=m.root
          JOIN library_view_paths p ON p.source_key='local:' || r.id WHERE p.view_id=?)`
		args = append(args, viewID)
	}
	switch view {
	case "", "all":
	case "favorites":
		filter += ` AND favorite=1`
	case "continue":
		filter += ` AND position_sec>0 AND position_sec<duration_sec`
	default:
		return nil, 0, ErrLibraryInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if library != nil {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM local_movie_libraries WHERE id=?`, *library).Scan(&exists); err != nil {
			return nil, 0, err
		}
		filter += ` AND library_id=?`
		args = append(args, *library)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*)`+filter, args...).Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+localMovieFields+filter+` ORDER BY title COLLATE NOCASE,year,library_id,id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []contracts.LocalMovie{}
	for rows.Next() {
		item, err := readLocalMovie(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, count, rows.Err()
}

func (s *SQLiteStore) LocalMovie(ctx context.Context, id, movie string) (contracts.LocalMovie, error) {
	return readLocalMovie(s.db.QueryRowContext(ctx, `SELECT `+localMovieFields+` FROM local_movie_catalog WHERE library_id=? AND id=?`, id, movie))
}

func (s *SQLiteStore) EditLocalMovie(ctx context.Context, id, movie string, p contracts.LocalMoviePatch) (contracts.LocalMovie, error) {
	if p.Title != nil {
		title := strings.TrimSpace(*p.Title)
		p.Title = &title
		if len(title) > 1024 {
			return contracts.LocalMovie{}, ErrLibraryInvalid
		}
	}
	if (p.Rating != nil && (*p.Rating < 0 || *p.Rating > 5)) || (p.Position != nil && *p.Position < 0) || (p.Duration != nil && *p.Duration < 0) {
		return contracts.LocalMovie{}, ErrLibraryInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.LocalMovie{}, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `UPDATE local_movies SET user_title=COALESCE(?,user_title),favorite=COALESCE(?,favorite),rating=COALESCE(?,rating),position_sec=COALESCE(?,position_sec),duration_sec=COALESCE(?,duration_sec) WHERE library_id=? AND id=?`, p.Title, p.Favorite, p.Rating, p.Position, p.Duration, id, movie)
	if err != nil {
		return contracts.LocalMovie{}, err
	}
	item, err := readLocalMovie(tx.QueryRowContext(ctx, `SELECT `+localMovieFields+` FROM local_movie_catalog WHERE library_id=? AND id=?`, id, movie))
	if err != nil {
		return contracts.LocalMovie{}, err
	}
	return item, tx.Commit()
}

func (s *SQLiteStore) LocalMediaPath(ctx context.Context, id, movie string) (string, string, error) {
	root, rel, _, err := s.LocalMediaBinding(ctx, id, movie)
	return root, rel, err
}
func (s *SQLiteStore) LocalMediaBinding(ctx context.Context, id, movie string) (root, rel, key string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT root,relative_path,COALESCE(f.file_key,'') FROM local_movies m LEFT JOIN local_file_identity f ON f.movie_id=m.id WHERE m.library_id=? AND m.id=?`, id, movie).Scan(&root, &rel, &key)
	return
}

func (s *SQLiteStore) LocalSidecars(ctx context.Context, library, movie string) (root, rel, key, poster, subtitle string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT m.root,m.relative_path,COALESCE(f.file_key,''),c.poster,c.subtitle FROM local_movies m
 LEFT JOIN local_file_identity f ON f.movie_id=m.id
 JOIN local_sidecars c ON c.movie_id=m.id AND c.library_id=m.library_id
 JOIN local_sidecar_grants g ON g.library_id=m.library_id WHERE m.library_id=? AND m.id=?`, library, movie).Scan(&root, &rel, &key, &poster, &subtitle)
	return
}

type LocalSequenceFile struct {
	ID, Library, Root, Relative, Title string
	Position, Duration                 float64
}

// Stream candidates to the grouping code without exposing absolute paths in JSON.
func (s *SQLiteStore) VisitLocalSequence(ctx context.Context, library, root, prefix, viewID string, episodes bool, visit func(LocalSequenceFile)) error {
	filter := " WHERE 1=1"
	args := []any{}
	if library != "" {
		var found bool
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM local_movie_libraries WHERE id=?`, library).Scan(&found); err != nil {
			return err
		}
		filter += " AND m.library_id=?"
		args = append(args, library)
	}
	if root != "" {
		filter += " AND m.root=? AND m.relative_path>=? AND m.relative_path<?"
		args = append(args, root, prefix, prefix+"\U0010ffff")
	}
	if viewID != "" {
		filter += ` AND m.root IN (SELECT r.path FROM local_root_ids r JOIN library_view_paths p ON p.source_key='local:' || r.id WHERE p.view_id=?)`
		args = append(args, viewID)
	}
	if episodes {
		filter += ` AND m.relative_path GLOB '*[Ss][0-9]*[Ee][0-9]*'`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.id,m.library_id,m.root,m.relative_path,c.title,m.position_sec,m.duration_sec FROM local_movies m JOIN local_movie_catalog c ON c.id=m.id`+filter, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var file LocalSequenceFile
		if err := rows.Scan(&file.ID, &file.Library, &file.Root, &file.Relative, &file.Title, &file.Position, &file.Duration); err != nil {
			return err
		}
		visit(file)
	}
	return rows.Err()
}
