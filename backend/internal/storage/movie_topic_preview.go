package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// MovieTopicPreview groups unique targets according to the corresponding movie tag write.
type MovieTopicPreview struct {
	Changed   []string `json:"wouldChangeIds"`
	Unchanged []string `json:"unchangedIds"`
	Missing   []string `json:"missingIds"`
}

// PreviewMovieTopicChanges evaluates membership from one read transaction and never creates snapshot batches.
func (s *SQLiteStore) PreviewMovieTopicChanges(ctx context.Context, ids []string, set *[]string, add, remove []string) (MovieTopicPreview, error) {
	out := MovieTopicPreview{Changed: []string{}, Unchanged: []string{}, Missing: []string{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if seen[id] {
			continue
		}
		seen[id] = true
		before, _, err := readMovieUserPrefsSnapshotTx(ctx, tx, id)
		if errors.Is(err, ErrMovieNotFoundForPatch) {
			out.Missing = append(out.Missing, id)
			continue
		}
		if err != nil {
			return out, err
		}
		next, err := nextMovieUserTags(before.UserTags, set, add, remove)
		if err != nil {
			return out, err
		}
		if sameUserTagSet(before.UserTags, next) {
			out.Unchanged = append(out.Unchanged, id)
		} else {
			out.Changed = append(out.Changed, id)
		}
	}
	return out, nil
}
