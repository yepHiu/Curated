package storage

import (
	"context"
	"database/sql"
	"fmt"
)

const ownershipMigration = "0074_movie_libraries.sql"

// The ownership change must be additive. SQLite total_changes also counts
// trigger/FK writes. Require exactly one insert per source row plus the library.
// Together with unique membership keys and foreign keys this rules out
// accidental writes to existing rows, including same-count replacements.
func migrateMovieOwnership(ctx context.Context, tx *sql.Tx, statement string) error {
	var before int64
	if err := tx.QueryRowContext(ctx, `SELECT total_changes()`).Scan(&before); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, statement); err != nil {
		return err
	}
	var valid bool
	if err := tx.QueryRowContext(ctx, `SELECT
  total_changes()-? = 1 + (SELECT count(*) FROM movies) + (SELECT count(*) FROM library_paths)
  AND (SELECT count(*) FROM movie_libraries) = 1
  AND EXISTS(SELECT 1 FROM movie_libraries WHERE id='legacy-movies' AND profile='legacy')
  AND (SELECT count(*) FROM movie_library_items) = (SELECT count(*) FROM movies)
  AND (SELECT count(*) FROM movie_library_roots) = (SELECT count(*) FROM library_paths)`, before).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("library ownership did not preserve the original catalog")
	}
	return nil
}
