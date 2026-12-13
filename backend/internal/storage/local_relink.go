package storage

import (
	"context"
	"database/sql"
)

// A target must be a freshly scanned entry with no user data. Compare the
// complete binding again inside the write transaction, including after a scan.
type LocalRelinkPair struct {
	SourceRoot, SourceRel, SourceKey           string
	TargetID, TargetRoot, TargetRel, TargetKey string
	Revision                                   int64
}

type localRowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const untouchedLocalMovie = `NOT EXISTS(SELECT 1 FROM local_wikidata WHERE movie_id=t.id)
 AND t.user_title='' AND t.favorite=0 AND t.rating=0 AND t.position_sec=0 AND t.duration_sec=0`

func relinkPair(ctx context.Context, q localRowQuery, library, movie, root, rel string) (LocalRelinkPair, error) {
	var p LocalRelinkPair
	err := q.QueryRowContext(ctx, `SELECT m.root,m.relative_path,COALESCE(a.file_key,''),t.id,t.root,t.relative_path,b.file_key,l.revision
 FROM local_movies m JOIN local_movie_libraries l ON l.id=m.library_id
 LEFT JOIN local_file_identity a ON a.movie_id=m.id
 JOIN local_movies t ON t.library_id=m.library_id AND t.id<>m.id
 JOIN local_file_identity b ON b.movie_id=t.id
 WHERE m.library_id=? AND m.id=? AND t.root=? AND t.relative_path=?
 AND `+untouchedLocalMovie, library, movie, root, rel).Scan(&p.SourceRoot, &p.SourceRel, &p.SourceKey, &p.TargetID, &p.TargetRoot, &p.TargetRel, &p.TargetKey, &p.Revision)
	if err == sql.ErrNoRows {
		return p, ErrLibraryConflict
	}
	return p, err
}
func (s *SQLiteStore) LocalRelinkPair(ctx context.Context, library, movie, root, rel string) (LocalRelinkPair, error) {
	return relinkPair(ctx, s.db, library, movie, root, rel)
}

func (s *SQLiteStore) RelinkLocalMovie(ctx context.Context, library, movie string, p LocalRelinkPair) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := relinkPair(ctx, tx, library, movie, p.TargetRoot, p.TargetRel)
	if err != nil {
		return err
	}
	if current != p {
		return ErrLibraryConflict
	}
	// Free the destination path in this transaction only. Keep the source UUID,
	// title override, rating and playback. Take the scanned fields from the target.
	var title string
	var year int
	if err = tx.QueryRowContext(ctx, `SELECT title,year FROM local_movies WHERE id=?`, p.TargetID).Scan(&title, &year); err != nil {
		return err
	}
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM local_sidecars WHERE movie_id=?`, []any{movie}},
		{`UPDATE local_sidecars SET movie_id=? WHERE movie_id=?`, []any{movie, p.TargetID}},
		{`DELETE FROM local_nfo_metadata WHERE movie_id=?`, []any{movie}},
		{`UPDATE local_nfo_metadata SET movie_id=? WHERE movie_id=?`, []any{movie, p.TargetID}},
		{`DELETE FROM local_movies WHERE id=?`, []any{p.TargetID}},
		{`UPDATE local_movies SET root=?,relative_path=?,title=?,year=? WHERE id=?`, []any{p.TargetRoot, p.TargetRel, title, year, movie}},
		{`INSERT INTO local_file_identity(movie_id,file_key) VALUES(?,?) ON CONFLICT(movie_id) DO UPDATE SET file_key=excluded.file_key`, []any{movie, p.TargetKey}},
		{`UPDATE local_movie_libraries SET revision=revision+1 WHERE id=?`, []any{library}},
	} {
		if _, err := tx.ExecContext(ctx, stmt.sql, stmt.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
