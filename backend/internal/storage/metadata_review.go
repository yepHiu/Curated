package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"curated-backend/internal/contracts"
)

// ListMetadataScrapeBatches returns recent scrape batches with aggregate counts.
func (s *SQLiteStore) ListMetadataScrapeBatches(ctx context.Context, limit, offset int) (contracts.MetadataScrapeBatchListDTO, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM metadata_scrape_batches`).Scan(&total); err != nil {
		return contracts.MetadataScrapeBatchListDTO{}, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, trigger_kind, task_id, provider, movie_count, applied_count, skipped_count, reverted_count, created_at, finished_at
		FROM metadata_scrape_batches
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return contracts.MetadataScrapeBatchListDTO{}, err
	}
	defer rows.Close()

	items := make([]contracts.MetadataScrapeBatchDTO, 0)
	for rows.Next() {
		var b contracts.MetadataScrapeBatchDTO
		if err := rows.Scan(&b.ID, &b.TriggerKind, &b.TaskID, &b.Provider, &b.MovieCount, &b.AppliedCount, &b.SkippedCount, &b.RevertedCount, &b.CreatedAt, &b.FinishedAt); err != nil {
			return contracts.MetadataScrapeBatchListDTO{}, err
		}
		items = append(items, b)
	}
	if err := rows.Err(); err != nil {
		return contracts.MetadataScrapeBatchListDTO{}, err
	}
	return contracts.MetadataScrapeBatchListDTO{Items: items, Total: total}, nil
}

// GetMetadataScrapeBatch returns one scrape batch header together with its field-level diffs and skips.
func (s *SQLiteStore) GetMetadataScrapeBatch(ctx context.Context, batchID string) (contracts.MetadataScrapeBatchDetailDTO, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return contracts.MetadataScrapeBatchDetailDTO{}, ErrScrapeBatchNotFound
	}
	var b contracts.MetadataScrapeBatchDTO
	err := s.db.QueryRowContext(ctx, `
		SELECT id, trigger_kind, task_id, provider, movie_count, applied_count, skipped_count, reverted_count, created_at, finished_at
		FROM metadata_scrape_batches
		WHERE id = ?`, batchID).
		Scan(&b.ID, &b.TriggerKind, &b.TaskID, &b.Provider, &b.MovieCount, &b.AppliedCount, &b.SkippedCount, &b.RevertedCount, &b.CreatedAt, &b.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.MetadataScrapeBatchDetailDTO{}, ErrScrapeBatchNotFound
	}
	if err != nil {
		return contracts.MetadataScrapeBatchDetailDTO{}, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.batch_id, c.movie_id,
			COALESCE(m.code, ''), COALESCE(NULLIF(TRIM(m.user_title), ''), m.title, ''),
			c.field_name, c.action, c.before_value, c.after_value,
			c.before_source_kind, c.before_source_detail, c.before_protected, c.before_cleared, c.before_revision,
			c.after_source_kind, c.after_source_detail, c.after_revision,
			c.skip_reason, c.reverted_at, c.revert_batch_id, c.created_at
		FROM metadata_scrape_changes c
		LEFT JOIN movies m ON m.id = c.movie_id
		WHERE c.batch_id = ?
		ORDER BY c.created_at ASC, c.id ASC`, batchID)
	if err != nil {
		return contracts.MetadataScrapeBatchDetailDTO{}, err
	}
	defer rows.Close()

	changes := make([]contracts.MetadataScrapeChangeDTO, 0)
	for rows.Next() {
		var c contracts.MetadataScrapeChangeDTO
		var bProt, bClear int
		if err := rows.Scan(
			&c.ID, &c.BatchID, &c.MovieID,
			&c.MovieCode, &c.MovieTitle,
			&c.FieldName, &c.Action, &c.BeforeValue, &c.AfterValue,
			&c.BeforeSourceKind, &c.BeforeSourceDetail, &bProt, &bClear, &c.BeforeRevision,
			&c.AfterSourceKind, &c.AfterSourceDetail, &c.AfterRevision,
			&c.SkipReason, &c.RevertedAt, &c.RevertBatchID, &c.CreatedAt,
		); err != nil {
			return contracts.MetadataScrapeBatchDetailDTO{}, err
		}
		c.BeforeProtected = bProt == 1
		c.BeforeCleared = bClear == 1
		changes = append(changes, c)
	}
	if err := rows.Err(); err != nil {
		return contracts.MetadataScrapeBatchDetailDTO{}, err
	}
	return contracts.MetadataScrapeBatchDetailDTO{Batch: b, Changes: changes}, nil
}

type revertChangeRow struct {
	ID                 string
	MovieID            string
	FieldName          string
	Action             string
	BeforeValue        string
	BeforeSourceKind   string
	BeforeSourceDetail string
	BeforeProtected    bool
	BeforeCleared      bool
	BeforeRevision     int64
	AfterRevision      int64
	RevertedAt         string
}

// RevertMetadataScrapeChanges performs revision-checked, conflict-aware undo for selected scrape changes
// (or every applied change in the batch when changeIDs is empty).
func (s *SQLiteStore) RevertMetadataScrapeChanges(ctx context.Context, batchID string, changeIDs []string) (contracts.RevertMetadataScrapeResultDTO, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return contracts.RevertMetadataScrapeResultDTO{}, ErrScrapeBatchNotFound
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.RevertMetadataScrapeResultDTO{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM metadata_scrape_batches WHERE id = ?`, batchID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return contracts.RevertMetadataScrapeResultDTO{}, ErrScrapeBatchNotFound
		}
		return contracts.RevertMetadataScrapeResultDTO{}, err
	}

	var rows *sql.Rows
	if len(changeIDs) == 0 {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, movie_id, field_name, action, before_value,
				before_source_kind, before_source_detail, before_protected, before_cleared, before_revision,
				after_revision, reverted_at
			FROM metadata_scrape_changes
			WHERE batch_id = ? AND action = 'applied'
			ORDER BY created_at ASC, id ASC`, batchID)
	} else {
		clean := canonicalStringSlice(changeIDs)
		args := make([]any, 0, len(clean)+1)
		args = append(args, batchID)
		for _, id := range clean {
			args = append(args, id)
		}
		rows, err = tx.QueryContext(ctx, `
			SELECT id, movie_id, field_name, action, before_value,
				before_source_kind, before_source_detail, before_protected, before_cleared, before_revision,
				after_revision, reverted_at
			FROM metadata_scrape_changes
			WHERE batch_id = ? AND id IN (`+inClausePlaceholders(len(clean))+`)
			ORDER BY created_at ASC, id ASC`, args...)
	}
	if err != nil {
		return contracts.RevertMetadataScrapeResultDTO{}, err
	}
	targets := make([]revertChangeRow, 0)
	for rows.Next() {
		var r revertChangeRow
		var bProt, bClear int
		if err := rows.Scan(
			&r.ID, &r.MovieID, &r.FieldName, &r.Action, &r.BeforeValue,
			&r.BeforeSourceKind, &r.BeforeSourceDetail, &bProt, &bClear, &r.BeforeRevision,
			&r.AfterRevision, &r.RevertedAt,
		); err != nil {
			_ = rows.Close()
			return contracts.RevertMetadataScrapeResultDTO{}, err
		}
		r.BeforeProtected = bProt == 1
		r.BeforeCleared = bClear == 1
		targets = append(targets, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return contracts.RevertMetadataScrapeResultDTO{}, err
	}
	_ = rows.Close()

	ts := nowUTC()
	revertBatchID := newOpaqueMetadataID("mrev")
	result := contracts.RevertMetadataScrapeResultDTO{
		BatchID: batchID,
		Items:   make([]contracts.RevertMetadataScrapeItemResultDTO, 0, len(targets)),
	}

	for _, ch := range targets {
		item := contracts.RevertMetadataScrapeItemResultDTO{
			ChangeID:  ch.ID,
			MovieID:   ch.MovieID,
			FieldName: ch.FieldName,
		}
		if ch.Action != "applied" {
			item.Status = "not_applicable"
			item.Reason = "change_was_not_applied"
			result.Items = append(result.Items, item)
			continue
		}
		if ch.RevertedAt != "" {
			item.Status = "already_reverted"
			result.AlreadyRevertedCount++
			result.Items = append(result.Items, item)
			continue
		}

		current, err := getMovieFieldOwnershipTx(ctx, tx, ch.MovieID, ch.FieldName)
		if err != nil {
			return contracts.RevertMetadataScrapeResultDTO{}, err
		}
		if current.Revision != ch.AfterRevision {
			item.Status = "conflict_skipped"
			item.Reason = "field_modified_after_scrape"
			result.ConflictSkippedCount++
			result.Items = append(result.Items, item)
			continue
		}

		if err := restoreMovieFieldValueTx(ctx, tx, ch.MovieID, ch.FieldName, ch.BeforeValue, ch.BeforeProtected, ch.BeforeCleared, ts); err != nil {
			if errors.Is(err, ErrMovieNotFoundForPatch) {
				item.Status = "conflict_skipped"
				item.Reason = "movie_deleted"
				result.ConflictSkippedCount++
				result.Items = append(result.Items, item)
				continue
			}
			return contracts.RevertMetadataScrapeResultDTO{}, err
		}

		restored := fieldOwnershipRow{
			FieldName:    ch.FieldName,
			SourceKind:   ch.BeforeSourceKind,
			SourceDetail: ch.BeforeSourceDetail,
			Protected:    ch.BeforeProtected,
			ValueCleared: ch.BeforeCleared,
			Revision:     current.Revision + 1,
			UpdatedAt:    ts,
		}
		if err := upsertFieldOwnershipTx(ctx, tx, ch.MovieID, restored); err != nil {
			return contracts.RevertMetadataScrapeResultDTO{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE metadata_scrape_changes SET reverted_at = ?, revert_batch_id = ? WHERE id = ?`, ts, revertBatchID, ch.ID); err != nil {
			return contracts.RevertMetadataScrapeResultDTO{}, err
		}

		item.Status = "reverted"
		result.RevertedCount++
		result.Items = append(result.Items, item)
	}

	if result.RevertedCount > 0 {
		result.RevertBatchID = revertBatchID
		if _, err := tx.ExecContext(ctx, `UPDATE metadata_scrape_batches SET reverted_count = reverted_count + ? WHERE id = ?`, result.RevertedCount, batchID); err != nil {
			return contracts.RevertMetadataScrapeResultDTO{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return contracts.RevertMetadataScrapeResultDTO{}, err
	}
	return result, nil
}

func restoreMovieFieldValueTx(ctx context.Context, tx *sql.Tx, movieID, fieldName, value string, protected, cleared bool, ts string) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM movies WHERE id = ?`, movieID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMovieNotFoundForPatch
		}
		return err
	}
	switch fieldName {
	case "title":
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET title = ?, updated_at = ? WHERE id = ?`, value, ts, movieID); err != nil {
			return err
		}
	case "studio":
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET studio = ?, updated_at = ? WHERE id = ?`, value, ts, movieID); err != nil {
			return err
		}
	case "summary":
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET summary = ?, updated_at = ? WHERE id = ?`, value, ts, movieID); err != nil {
			return err
		}
	case "release_date":
		year := 0
		if y, ok := yearFromDateString(value); ok {
			year = y
		}
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET release_date = ?, year = ?, updated_at = ? WHERE id = ?`, value, year, ts, movieID); err != nil {
			return err
		}
	case "runtime_minutes":
		mins := 0
		if strings.TrimSpace(value) != "" {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return fmt.Errorf("invalid runtime before value %q: %w", value, err)
			}
			mins = n
		}
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET runtime_minutes = ?, updated_at = ? WHERE id = ?`, mins, ts, movieID); err != nil {
			return err
		}
	case "director":
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET director = ?, updated_at = ? WHERE id = ?`, value, ts, movieID); err != nil {
			return err
		}
	case "rating":
		rating := 0.0
		if strings.TrimSpace(value) != "" {
			f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return fmt.Errorf("invalid rating before value %q: %w", value, err)
			}
			rating = f
		}
		if _, err := tx.ExecContext(ctx, `UPDATE movies SET rating = ?, updated_at = ? WHERE id = ?`, rating, ts, movieID); err != nil {
			return err
		}
	case "metadata_tags":
		tags, err := decodeStringListValue(value)
		if err != nil {
			return fmt.Errorf("decode metadata_tags before value: %w", err)
		}
		if err := replaceMovieTags(ctx, tx, movieID, tags); err != nil {
			return err
		}
	case "actors":
		actors, err := decodeStringListValue(value)
		if err != nil {
			return fmt.Errorf("decode actors before value: %w", err)
		}
		if err := replaceMovieActors(ctx, tx, movieID, actors); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%w: %s", ErrInvalidMetadataField, fieldName)
	}
	_ = protected
	_ = cleared
	return nil
}
