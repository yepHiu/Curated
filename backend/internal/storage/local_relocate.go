package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"slices"
)

type LocalRootFile struct{ ID, Root, Relative, Key string }
type LocalRootSnapshot struct {
	Revision int64
	Files    []LocalRootFile
}

// Read a stable list in path order. Validate destinations against the entire
// configuration, including the former roots, before accessing their files.
func localRootSnapshot(ctx context.Context, tx *sql.Tx, id string, moves map[string]string) (LocalRootSnapshot, error) {
	var snapshot LocalRootSnapshot
	if len(moves) == 0 || len(moves) > 64 {
		return snapshot, ErrLibraryInvalid
	}
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM local_movie_libraries WHERE id=?`, id).Scan(&snapshot.Revision); err != nil {
		return snapshot, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT path FROM local_movie_roots WHERE library_id=? ORDER BY path`, id)
	if err != nil {
		return snapshot, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var path string
		if err = rows.Scan(&path); err != nil {
			return snapshot, err
		}
		paths = append(paths, path)
	}
	if err = rows.Err(); err != nil {
		return snapshot, err
	}
	old := len(paths)
	for from, to := range moves {
		if !slices.Contains(paths[:old], from) || to == "" {
			return snapshot, ErrLibraryInvalid
		}
		if _, err := os.Lstat(from); !errors.Is(err, os.ErrNotExist) {
			return snapshot, ErrLibraryConflict
		}
		paths = append(paths, to)
	}
	normalized := slices.Clone(paths)
	if err = validateLocalRoots(ctx, tx, id, normalized); err != nil {
		return snapshot, err
	}
	if !slices.Equal(paths, normalized) {
		return snapshot, ErrLibraryInvalid
	}
	files, err := tx.QueryContext(ctx, `SELECT m.id,m.root,m.relative_path,COALESCE(f.file_key,'') FROM local_movies m LEFT JOIN local_file_identity f ON f.movie_id=m.id WHERE library_id=? ORDER BY root,relative_path`, id)
	if err != nil {
		return snapshot, err
	}
	defer files.Close()
	for files.Next() {
		var f LocalRootFile
		if err = files.Scan(&f.ID, &f.Root, &f.Relative, &f.Key); err != nil {
			return snapshot, err
		}
		if _, ok := moves[f.Root]; ok {
			snapshot.Files = append(snapshot.Files, f)
		}
	}
	return snapshot, files.Err()
}
func (s *SQLiteStore) PreviewLocalRoots(ctx context.Context, id string, moves map[string]string) (LocalRootSnapshot, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LocalRootSnapshot{}, err
	}
	defer tx.Rollback()
	return localRootSnapshot(ctx, tx, id, moves)
}

// Do not hold a SQLite transaction while walking a potentially slow disk.
// Revalidate the complete selected index after probing the files.
func (s *SQLiteStore) RelocateLocalRoots(ctx context.Context, id string, moves map[string]string, expected LocalRootSnapshot, keys map[string]string) error {
	if !s.scanRootsMu.TryLock() {
		return ErrLibraryConflict
	}
	defer s.scanRootsMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	snapshot, err := localRootSnapshot(ctx, tx, id, moves)
	if err != nil {
		return err
	}
	if snapshot.Revision != expected.Revision || !slices.Equal(snapshot.Files, expected.Files) {
		return ErrLibraryConflict
	}
	for from, to := range moves {
		if _, err = tx.ExecContext(ctx, `INSERT INTO local_movie_roots(library_id,path) VALUES(?,?)`, id, to); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE local_movies SET root=? WHERE library_id=? AND root=?`, to, id, from); err != nil {
			return err
		}
		// Carry the stable ID to the target before removing the old root.
		if _, err = tx.ExecContext(ctx, `DELETE FROM local_root_ids WHERE path=?`, to); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE local_root_ids SET path=? WHERE path=?`, to, from); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM local_movie_roots WHERE library_id=? AND path=?`, id, from); err != nil {
			return err
		}
	}
	for _, f := range snapshot.Files {
		if keys[f.ID] == "" || f.Key == "" {
			return ErrLibraryConflict
		}
		if _, err = tx.ExecContext(ctx, `UPDATE local_file_identity SET file_key=? WHERE movie_id=?`, keys[f.ID], f.ID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE local_movie_libraries SET revision=revision+1 WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
