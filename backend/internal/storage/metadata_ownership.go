package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"curated-backend/internal/contracts"
)

var (
	// ErrInvalidMetadataField is returned when a field name is not one of the 9 tracked metadata fields.
	ErrInvalidMetadataField = errors.New("invalid metadata field")
	// ErrInvalidProtectionAction is returned when a field protection action is unknown.
	ErrInvalidProtectionAction = errors.New("invalid field protection action")
	// ErrScrapeBatchNotFound is returned when a scrape batch id does not exist.
	ErrScrapeBatchNotFound = errors.New("metadata scrape batch not found")
)

type fieldOwnershipRow struct {
	FieldName    string
	SourceKind   string
	SourceDetail string
	Protected    bool
	ValueCleared bool
	Revision     int64
	UpdatedAt    string
}

func defaultFieldOwnership(fieldName string) fieldOwnershipRow {
	return fieldOwnershipRow{
		FieldName:  fieldName,
		SourceKind: "unknown",
	}
}

func isValidMetadataField(fieldName string) bool {
	return slices.Contains(contracts.MovieTrackedMetadataFields, strings.TrimSpace(fieldName))
}

func newOpaqueMetadataID(prefix string) string {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return prefix + "-" + hex.EncodeToString(buf[:])
}

func formatRuntimeValue(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func formatRatingValue(v float64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func canonicalStringSlice(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

func encodeStringListValue(values []string) string {
	canon := canonicalStringSlice(values)
	b, _ := json.Marshal(canon)
	return string(b)
}

func decodeStringListValue(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func yearFromDateString(dateStr string) (int, bool) {
	s := strings.TrimSpace(dateStr)
	if len(s) < 4 {
		return 0, false
	}
	y, err := strconv.Atoi(s[:4])
	if err != nil || y < 1800 || y > 3000 {
		return 0, false
	}
	return y, true
}

func loadMovieOwnershipMapTx(ctx context.Context, tx *sql.Tx, movieID string) (map[string]fieldOwnershipRow, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at
		FROM movie_field_ownership
		WHERE movie_id = ?`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]fieldOwnershipRow, len(contracts.MovieTrackedMetadataFields))
	for rows.Next() {
		var r fieldOwnershipRow
		var prot, cleared int
		if err := rows.Scan(&r.FieldName, &r.SourceKind, &r.SourceDetail, &prot, &cleared, &r.Revision, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Protected = prot == 1
		r.ValueCleared = cleared == 1
		out[r.FieldName] = r
	}
	return out, rows.Err()
}

func getMovieFieldOwnershipTx(ctx context.Context, tx *sql.Tx, movieID, fieldName string) (fieldOwnershipRow, error) {
	r := defaultFieldOwnership(fieldName)
	var prot, cleared int
	err := tx.QueryRowContext(ctx, `
		SELECT source_kind, source_detail, protected, value_cleared, revision, updated_at
		FROM movie_field_ownership
		WHERE movie_id = ? AND field_name = ?`, movieID, fieldName).
		Scan(&r.SourceKind, &r.SourceDetail, &prot, &cleared, &r.Revision, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	r.Protected = prot == 1
	r.ValueCleared = cleared == 1
	return r, nil
}

func upsertFieldOwnershipTx(ctx context.Context, tx *sql.Tx, movieID string, r fieldOwnershipRow) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO movie_field_ownership (
			movie_id, field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(movie_id, field_name) DO UPDATE SET
			source_kind = excluded.source_kind,
			source_detail = excluded.source_detail,
			protected = excluded.protected,
			value_cleared = excluded.value_cleared,
			revision = excluded.revision,
			updated_at = excluded.updated_at`,
		movieID,
		r.FieldName,
		r.SourceKind,
		r.SourceDetail,
		boolToInt(r.Protected),
		boolToInt(r.ValueCleared),
		r.Revision,
		r.UpdatedAt,
	)
	return err
}

func bumpFieldOwnershipTx(ctx context.Context, tx *sql.Tx, movieID, fieldName, sourceKind, sourceDetail string, protected, cleared bool, ts string) (fieldOwnershipRow, fieldOwnershipRow, error) {
	before, err := getMovieFieldOwnershipTx(ctx, tx, movieID, fieldName)
	if err != nil {
		return before, fieldOwnershipRow{}, err
	}
	after := fieldOwnershipRow{
		FieldName:    fieldName,
		SourceKind:   sourceKind,
		SourceDetail: sourceDetail,
		Protected:    protected,
		ValueCleared: cleared,
		Revision:     before.Revision + 1,
		UpdatedAt:    ts,
	}
	if err := upsertFieldOwnershipTx(ctx, tx, movieID, after); err != nil {
		return before, fieldOwnershipRow{}, err
	}
	return before, after, nil
}

func (s *SQLiteStore) loadMovieFieldProvenance(ctx context.Context, movieID string) ([]contracts.MovieFieldProvenanceDTO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT field_name, source_kind, source_detail, protected, value_cleared, revision, updated_at
		FROM movie_field_ownership
		WHERE movie_id = ?`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byField := make(map[string]contracts.MovieFieldProvenanceDTO, len(contracts.MovieTrackedMetadataFields))
	for rows.Next() {
		var dto contracts.MovieFieldProvenanceDTO
		var prot, cleared int
		if err := rows.Scan(&dto.FieldName, &dto.SourceKind, &dto.SourceDetail, &prot, &cleared, &dto.Revision, &dto.UpdatedAt); err != nil {
			return nil, err
		}
		dto.Protected = prot == 1
		dto.ValueCleared = cleared == 1
		byField[dto.FieldName] = dto
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]contracts.MovieFieldProvenanceDTO, 0, len(contracts.MovieTrackedMetadataFields))
	for _, field := range contracts.MovieTrackedMetadataFields {
		if dto, ok := byField[field]; ok {
			out = append(out, dto)
		} else {
			out = append(out, contracts.MovieFieldProvenanceDTO{
				FieldName:  field,
				SourceKind: "unknown",
			})
		}
	}
	return out, nil
}

func listMovieActorNamesTx(ctx context.Context, tx *sql.Tx, movieID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.name FROM movie_actors ma
		INNER JOIN actors a ON a.id = ma.actor_id
		WHERE ma.movie_id = ?
		ORDER BY a.name ASC`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func listMovieNFOTagNamesTx(ctx context.Context, tx *sql.Tx, movieID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT t.name FROM movie_tags mt
		INNER JOIN tags t ON t.id = mt.tag_id
		WHERE mt.movie_id = ? AND t.type = 'nfo'
		ORDER BY t.name ASC`, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// SetMovieFieldProtection updates the protection / explicit-clear state for one tracked scraped field.
// Actions: "confirm" (protect current value), "unlock" (follow scraper again), "clear" (protect empty value).
func (s *SQLiteStore) SetMovieFieldProtection(ctx context.Context, movieID, fieldName, action string) error {
	movieID = strings.TrimSpace(movieID)
	fieldName = strings.TrimSpace(fieldName)
	action = strings.TrimSpace(action)
	if movieID == "" {
		return ErrMovieNotFoundForPatch
	}
	if !isValidMetadataField(fieldName) {
		return fmt.Errorf("%w: %s", ErrInvalidMetadataField, fieldName)
	}
	switch action {
	case "confirm", "unlock", "clear":
	default:
		return fmt.Errorf("%w: %s", ErrInvalidProtectionAction, action)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM movies WHERE id = ?`, movieID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMovieNotFoundForPatch
		}
		return err
	}

	current, err := getMovieFieldOwnershipTx(ctx, tx, movieID, fieldName)
	if err != nil {
		return err
	}
	ts := nowUTC()

	switch action {
	case "confirm":
		srcKind := current.SourceKind
		if srcKind == "" || srcKind == "unknown" {
			srcKind = "manual"
		}
		if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, fieldName, srcKind, current.SourceDetail, true, current.ValueCleared, ts); err != nil {
			return err
		}
	case "unlock":
		// Drop any user_* display overlay so the field immediately reflects the scraped value again.
		switch fieldName {
		case "title":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_title = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "studio":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_studio = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "summary":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_summary = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "release_date":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_release_date = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "runtime_minutes":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_runtime_minutes = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		}
		srcKind := current.SourceKind
		if srcKind == "" {
			srcKind = "unknown"
		}
		if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, fieldName, srcKind, current.SourceDetail, false, false, ts); err != nil {
			return err
		}
	case "clear":
		switch fieldName {
		case "title":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_title = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "studio":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_studio = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "summary":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_summary = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "release_date":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_release_date = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "runtime_minutes":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET user_runtime_minutes = NULL, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "director":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET director = '', updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "rating":
			if _, err := tx.ExecContext(ctx, `UPDATE movies SET rating = 0, updated_at = ? WHERE id = ?`, ts, movieID); err != nil {
				return err
			}
		case "metadata_tags":
			if err := replaceMovieTags(ctx, tx, movieID, nil); err != nil {
				return err
			}
		case "actors":
			if err := replaceMovieActors(ctx, tx, movieID, nil); err != nil {
				return err
			}
		}
		if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, fieldName, "manual", "", true, true, ts); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ReconcileLegacyAITranslationOwnership re-attributes untouched 0075 backfill rows
// (manual, protected=1, revision=1) that originated from succeeded legacy
// ai_organization_translations records without a movie_translation_cache entry.
// Safe and idempotent to run after MigrateForStartup without breaking upgrade.Reconcile.
func (s *SQLiteStore) ReconcileLegacyAITranslationOwnership(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE movie_field_ownership
		SET source_kind = 'ai_translation'
		WHERE field_name IN ('title', 'summary')
		  AND source_kind = 'manual'
		  AND source_detail = ''
		  AND protected = 1
		  AND value_cleared = 0
		  AND revision = 1
		  AND EXISTS (
		    SELECT 1 FROM ai_organization_translations t
		    WHERE t.movie_id = movie_field_ownership.movie_id
		      AND t.kind = movie_field_ownership.field_name
		      AND t.status = 'succeeded'
		  )
		  AND NOT EXISTS (
		    SELECT 1 FROM movie_translation_cache c
		    WHERE c.movie_id = movie_field_ownership.movie_id
		      AND c.kind = movie_field_ownership.field_name
		  )`)
	return err
}

// MetadataSaveOptions carries optional batch/task metadata when persisting scraped movie data.
type MetadataSaveOptions struct {
	BatchID     string
	TriggerKind string
	TaskID      string
	SourceKind  string
}

func ensureScrapeBatchTx(ctx context.Context, tx *sql.Tx, batchID, triggerKind, taskID, provider, ts string) error {
	if strings.TrimSpace(triggerKind) == "" {
		triggerKind = "scrape"
	}
	_, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO metadata_scrape_batches (
			id, trigger_kind, task_id, provider, movie_count, applied_count, skipped_count, reverted_count, created_at, finished_at
		) VALUES (?, ?, ?, ?, 0, 0, 0, 0, ?, ?)`,
		batchID, triggerKind, taskID, provider, ts, ts)
	return err
}

func updateScrapeBatchCountsTx(ctx context.Context, tx *sql.Tx, batchID, provider string, appliedDelta, skippedDelta int, ts string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE metadata_scrape_batches SET
			movie_count = (SELECT COUNT(DISTINCT movie_id) FROM metadata_scrape_changes WHERE batch_id = ?),
			applied_count = applied_count + ?,
			skipped_count = skipped_count + ?,
			provider = CASE WHEN provider = '' THEN ? ELSE provider END,
			finished_at = ?
		WHERE id = ?`,
		batchID, appliedDelta, skippedDelta, provider, ts, batchID)
	return err
}

func insertScrapeChangeTx(
	ctx context.Context,
	tx *sql.Tx,
	batchID, movieID, fieldName, action string,
	beforeVal, afterVal string,
	before, after fieldOwnershipRow,
	skipReason, ts string,
) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO metadata_scrape_changes (
			id, batch_id, movie_id, field_name, action,
			before_value, after_value,
			before_source_kind, before_source_detail, before_protected, before_cleared, before_revision,
			after_source_kind, after_source_detail, after_revision,
			skip_reason, reverted_at, revert_batch_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', ?)`,
		newOpaqueMetadataID("mchg"),
		batchID, movieID, fieldName, action,
		beforeVal, afterVal,
		before.SourceKind, before.SourceDetail, boolToInt(before.Protected), boolToInt(before.ValueCleared), before.Revision,
		after.SourceKind, after.SourceDetail, after.Revision,
		skipReason, ts,
	)
	return err
}
