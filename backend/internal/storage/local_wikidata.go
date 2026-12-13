package storage

import "context"

// A response arriving after revocation or a configuration change cannot commit.
func (s *SQLiteStore) SaveLocalWikidata(ctx context.Context, library, movie string, revision int64, entity, title, description string) error {
	result, err := s.db.ExecContext(ctx, `INSERT INTO local_wikidata(movie_id,library_id,entity_id,title,description)
 SELECT m.id,m.library_id,?,?,? FROM local_movies m
 JOIN local_wikidata_grants g ON g.library_id=m.library_id
 JOIN local_movie_libraries l ON l.id=g.library_id
 WHERE m.library_id=? AND m.id=? AND l.revision=?
 ON CONFLICT(movie_id) DO UPDATE SET entity_id=excluded.entity_id,title=excluded.title,description=excluded.description`, entity, title, description, library, movie, revision)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrLibraryConflict
	}
	return nil
}
func (s *SQLiteStore) LocalWikidataPolicy(ctx context.Context, library, movie string) (int64, bool, error) {
	var revision int64
	var allowed bool
	err := s.db.QueryRowContext(ctx, `SELECT l.revision,EXISTS(SELECT 1 FROM local_wikidata_grants WHERE library_id=l.id) FROM local_movies m JOIN local_movie_libraries l ON l.id=m.library_id WHERE m.library_id=? AND m.id=?`, library, movie).Scan(&revision, &allowed)
	return revision, allowed, err
}
func (s *SQLiteStore) ClearLocalWikidata(ctx context.Context, library, movie string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM local_wikidata WHERE library_id=? AND movie_id=?`, library, movie)
	return err
}
