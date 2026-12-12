package storage

import (
	"context"
	"path/filepath"
	"strings"

	"curated-backend/internal/contracts"
	"github.com/google/uuid"
)

type LocalIndexEntry struct {
	Root, RelativePath, Title string
	Year                      int
}

// Discard results collected against stale settings. A rescan never prunes
// absent media and only replaces fields derived from the filename.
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
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO local_movies(id,library_id,root,relative_path,title,year) VALUES(?,?,?,?,?,?)
 ON CONFLICT(library_id,root,relative_path) DO UPDATE SET title=excluded.title,year=excluded.year
 WHERE local_movies.title<>excluded.title OR local_movies.year<>excluded.year`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, e := range entries {
		if !filepath.IsLocal(e.RelativePath) || !contracts.IsSupportedVideoExtension(filepath.Ext(e.RelativePath)) {
			return ErrLibraryInvalid
		}
		if _, err = stmt.ExecContext(ctx, uuid.NewString(), library.ID, e.Root, e.RelativePath, e.Title, e.Year); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const localMovieFields = `id,library_id,COALESCE(NULLIF(user_title,''),title),year,favorite,rating,position_sec,duration_sec`

func readLocalMovie(row interface{ Scan(...any) error }) (contracts.LocalMovie, error) {
	var m contracts.LocalMovie
	err := row.Scan(&m.ID, &m.LibraryID, &m.Title, &m.Year, &m.Favorite, &m.Rating, &m.Position, &m.Duration)
	return m, err
}

func (s *SQLiteStore) LocalMovies(ctx context.Context, id, query string, limit, offset int) ([]contracts.LocalMovie, int, error) {
	if limit < 1 || limit > 200 || offset < 0 {
		return nil, 0, ErrLibraryInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	const filter = ` FROM local_movies WHERE library_id=? AND instr(lower(COALESCE(NULLIF(user_title,''),title)),lower(?))>0`
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*)`+filter+`) FROM local_movie_libraries WHERE id=?`, id, query, id).Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+localMovieFields+filter+` ORDER BY 3 COLLATE NOCASE,year,id LIMIT ? OFFSET ?`, id, query, limit, offset)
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
	return readLocalMovie(s.db.QueryRowContext(ctx, `SELECT `+localMovieFields+` FROM local_movies WHERE library_id=? AND id=?`, id, movie))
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
	return readLocalMovie(s.db.QueryRowContext(ctx, `UPDATE local_movies SET user_title=COALESCE(?,user_title),favorite=COALESCE(?,favorite),rating=COALESCE(?,rating),position_sec=COALESCE(?,position_sec),duration_sec=COALESCE(?,duration_sec) WHERE library_id=? AND id=? RETURNING `+localMovieFields, p.Title, p.Favorite, p.Rating, p.Position, p.Duration, id, movie))
}

func (s *SQLiteStore) LocalMediaPath(ctx context.Context, id, movie string) (string, string, error) {
	var root, rel string
	err := s.db.QueryRowContext(ctx, `SELECT root,relative_path FROM local_movies WHERE library_id=? AND id=?`, id, movie).Scan(&root, &rel)
	return root, rel, err
}
