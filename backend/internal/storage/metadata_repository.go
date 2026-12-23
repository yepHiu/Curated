package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
)

// ErrMovieNotFoundForMetadata is returned when SaveMovieMetadata updates zero rows (unknown movie id).
var ErrMovieNotFoundForMetadata = errors.New("movie not found for metadata update")

// SaveMovieMetadata persists scraped metadata for a movie, respecting protected fields and recording diffs.
func (s *SQLiteStore) SaveMovieMetadata(ctx context.Context, metadata scraper.Metadata) error {
	return s.SaveMovieMetadataWithBatch(ctx, MetadataSaveOptions{}, metadata)
}

// SaveMovieMetadataWithBatch persists scraped metadata in one transaction, skipping any field marked protected
// in movie_field_ownership and recording field-level before/after diffs under metadata_scrape_batches.
func (s *SQLiteStore) SaveMovieMetadataWithBatch(ctx context.Context, opts MetadataSaveOptions, metadata scraper.Metadata) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var (
		curTitle, curStudio, curSummary, curReleaseDate, curDirector string
		curRuntime, curYear                                          int
		curRating                                                    float64
	)
	err = tx.QueryRowContext(
		ctx,
		`SELECT title, studio, summary, release_date, runtime_minutes, director, rating, year
		FROM movies WHERE id = ?`,
		metadata.MovieID,
	).Scan(&curTitle, &curStudio, &curSummary, &curReleaseDate, &curRuntime, &curDirector, &curRating, &curYear)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w (id=%s)", ErrMovieNotFoundForMetadata, metadata.MovieID)
	}
	if err != nil {
		return err
	}

	curTags, err := listMovieNFOTagNamesTx(ctx, tx, metadata.MovieID)
	if err != nil {
		return err
	}
	curActors, err := listMovieActorNamesTx(ctx, tx, metadata.MovieID)
	if err != nil {
		return err
	}
	ownership, err := loadMovieOwnershipMapTx(ctx, tx, metadata.MovieID)
	if err != nil {
		return err
	}

	ts := nowUTC()
	provider := strings.TrimSpace(metadata.Provider)
	sourceKind := strings.TrimSpace(opts.SourceKind)
	if sourceKind == "" {
		sourceKind = "scraper"
	}
	batchID := strings.TrimSpace(opts.BatchID)
	autoBatch := batchID == ""
	if autoBatch {
		batchID = newOpaqueMetadataID("mbatch")
	}
	batchCreated := false
	ensureBatch := func() error {
		if batchCreated {
			return nil
		}
		if err := ensureScrapeBatchTx(ctx, tx, batchID, opts.TriggerKind, opts.TaskID, provider, ts); err != nil {
			return err
		}
		batchCreated = true
		return nil
	}
	if !autoBatch {
		if err := ensureBatch(); err != nil {
			return err
		}
	}

	appliedCount := 0
	skippedCount := 0
	sets := make([]string, 0, 12)
	args := make([]any, 0, 14)

	ownFor := func(field string) fieldOwnershipRow {
		if r, ok := ownership[field]; ok {
			return r
		}
		return defaultFieldOwnership(field)
	}

	handleField := func(fieldName, beforeVal, afterVal string, applyFn func() error) error {
		before := ownFor(fieldName)
		if before.Protected {
			skipReason := "protected_" + before.SourceKind
			if before.ValueCleared {
				skipReason = "protected_cleared"
			}
			if err := ensureBatch(); err != nil {
				return err
			}
			if err := insertScrapeChangeTx(ctx, tx, batchID, metadata.MovieID, fieldName, "skipped_protected", beforeVal, afterVal, before, before, skipReason, ts); err != nil {
				return err
			}
			skippedCount++
			return nil
		}

		if err := applyFn(); err != nil {
			return err
		}
		after := before
		changedVal := beforeVal != afterVal
		if changedVal || before.SourceKind != sourceKind || before.SourceDetail != provider {
			after = fieldOwnershipRow{
				FieldName:    fieldName,
				SourceKind:   sourceKind,
				SourceDetail: provider,
				Protected:    false,
				ValueCleared: false,
				Revision:     before.Revision + 1,
				UpdatedAt:    ts,
			}
			if err := upsertFieldOwnershipTx(ctx, tx, metadata.MovieID, after); err != nil {
				return err
			}
		}
		if changedVal {
			if err := ensureBatch(); err != nil {
				return err
			}
			if err := insertScrapeChangeTx(ctx, tx, batchID, metadata.MovieID, fieldName, "applied", beforeVal, afterVal, before, after, "", ts); err != nil {
				return err
			}
			appliedCount++
		}
		return nil
	}

	nextTitle := coalesce(metadata.Title, metadata.Number)
	if err := handleField("title", curTitle, nextTitle, func() error {
		sets = append(sets, "title = ?")
		args = append(args, nextTitle)
		return nil
	}); err != nil {
		return err
	}

	nextStudio := coalesce(metadata.Studio, "Unknown")
	if err := handleField("studio", curStudio, nextStudio, func() error {
		sets = append(sets, "studio = ?")
		args = append(args, nextStudio)
		return nil
	}); err != nil {
		return err
	}

	nextSummary := coalesce(metadata.Summary, "Metadata pending scrape.")
	if err := handleField("summary", curSummary, nextSummary, func() error {
		sets = append(sets, "summary = ?")
		args = append(args, nextSummary)
		return nil
	}); err != nil {
		return err
	}

	if err := handleField("runtime_minutes", formatRuntimeValue(curRuntime), formatRuntimeValue(metadata.RuntimeMinutes), func() error {
		sets = append(sets, "runtime_minutes = ?")
		args = append(args, metadata.RuntimeMinutes)
		return nil
	}); err != nil {
		return err
	}

	if err := handleField("rating", formatRatingValue(curRating), formatRatingValue(metadata.Rating), func() error {
		sets = append(sets, "rating = ?")
		args = append(args, metadata.Rating)
		return nil
	}); err != nil {
		return err
	}

	if err := handleField("director", curDirector, metadata.Director, func() error {
		sets = append(sets, "director = ?")
		args = append(args, metadata.Director)
		return nil
	}); err != nil {
		return err
	}

	if err := handleField("release_date", curReleaseDate, metadata.ReleaseDate, func() error {
		sets = append(sets, "release_date = ?")
		args = append(args, metadata.ReleaseDate)
		if y, ok := yearFromDateString(metadata.ReleaseDate); ok {
			sets = append(sets, "year = ?")
			args = append(args, y)
		}
		return nil
	}); err != nil {
		return err
	}

	sets = append(sets, "provider = ?", "homepage = ?", "cover_url = ?", "thumb_url = ?", "preview_video_url = ?", "updated_at = ?")
	args = append(args, metadata.Provider, metadata.Homepage, metadata.CoverURL, metadata.ThumbURL, metadata.PreviewVideoURL, ts, metadata.MovieID)

	res, err := tx.ExecContext(ctx, `UPDATE movies SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w (id=%s)", ErrMovieNotFoundForMetadata, metadata.MovieID)
	}

	if err := handleField("actors", encodeStringListValue(curActors), encodeStringListValue(metadata.Actors), func() error {
		return replaceMovieActors(ctx, tx, metadata.MovieID, metadata.Actors)
	}); err != nil {
		return err
	}

	if err := handleField("metadata_tags", encodeStringListValue(curTags), encodeStringListValue(metadata.Tags), func() error {
		return replaceMovieTags(ctx, tx, metadata.MovieID, metadata.Tags)
	}); err != nil {
		return err
	}

	if err := replaceMediaAssets(ctx, tx, metadata); err != nil {
		return err
	}

	if batchCreated {
		if err := updateScrapeBatchCountsTx(ctx, tx, batchID, provider, appliedCount, skippedCount, ts); err != nil {
			return err
		}
	}

	_ = curYear
	return tx.Commit()
}

func replaceMovieActors(ctx context.Context, tx *sql.Tx, movieID string, actors []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM movie_actors WHERE movie_id = ?`, movieID); err != nil {
		return err
	}

	for _, actor := range actors {
		actor = strings.TrimSpace(actor)
		if actor == "" {
			continue
		}

		actorID, err := ensureActor(ctx, tx, actor)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO movie_actors (movie_id, actor_id) VALUES (?, ?)`,
			movieID,
			actorID,
		); err != nil {
			return err
		}
	}

	return nil
}

// replaceMovieMetadataTagsTx verifies the movie exists, then replaces only nfo-type tag links (same as scraper write path).
func replaceMovieMetadataTagsTx(ctx context.Context, tx *sql.Tx, movieID string, tags []string) error {
	var one int
	switch err := tx.QueryRowContext(ctx, `SELECT 1 FROM movies WHERE id = ?`, movieID).Scan(&one); {
	case errors.Is(err, sql.ErrNoRows):
		return ErrMovieNotFoundForPatch
	case err != nil:
		return err
	}
	return replaceMovieTags(ctx, tx, movieID, tags)
}

func replaceMovieTags(ctx context.Context, tx *sql.Tx, movieID string, tags []string) error {
	// Only replace scraper/metadata (nfo) links; user tags stay on movie_tags.
	if _, err := tx.ExecContext(ctx, `DELETE FROM movie_tags WHERE movie_id = ? AND tag_id IN (SELECT id FROM tags WHERE type = 'nfo')`, movieID); err != nil {
		return err
	}

	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}

		tagID, err := ensureTag(ctx, tx, tag)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO movie_tags (movie_id, tag_id) VALUES (?, ?)`,
			movieID,
			tagID,
		); err != nil {
			return err
		}
	}

	return nil
}

// replaceMediaAssets 保留多来源补全图片的原始 provider 与 Referer。
func replaceMediaAssets(ctx context.Context, tx *sql.Tx, metadata scraper.Metadata) error {
	if metadata.CoverURL != "" {
		source := metadataAssetSource(metadata, metadata.CoverURL)
		if err := upsertMediaAsset(ctx, tx, metadata.MovieID+":cover", metadata.MovieID, "cover", metadata.CoverURL, source.Provider, source.Homepage); err != nil {
			return err
		}
	}
	if metadata.ThumbURL != "" {
		source := metadataAssetSource(metadata, metadata.ThumbURL)
		if err := upsertMediaAsset(ctx, tx, metadata.MovieID+":thumb", metadata.MovieID, "thumb", metadata.ThumbURL, source.Provider, source.Homepage); err != nil {
			return err
		}
	}
	for index, previewURL := range metadata.PreviewImages {
		if previewURL == "" {
			continue
		}
		source := metadataAssetSource(metadata, previewURL)
		if err := upsertMediaAsset(ctx, tx, fmt.Sprintf("%s:preview:%02d", metadata.MovieID, index+1), metadata.MovieID, "preview_image", previewURL, source.Provider, source.Homepage); err != nil {
			return err
		}
	}
	return nil
}

// metadataAssetSource 为单源历史调用保留默认值，多源图片使用独立上下文。
func metadataAssetSource(metadata scraper.Metadata, resource string) scraper.AssetSource {
	if source, ok := metadata.AssetSources[resource]; ok {
		return source
	}
	return scraper.AssetSource{Provider: metadata.Provider, Homepage: metadata.Homepage}
}

func upsertMediaAsset(ctx context.Context, tx *sql.Tx, id, movieID, assetType, sourceURL, sourceProvider, refererURL string) error {
	_, err := tx.ExecContext(
		ctx,
		`INSERT INTO media_assets (id, movie_id, type, source_url, local_path, source_provider, referer_url, created_at, updated_at)
		VALUES (?, ?, ?, ?, '', ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			source_url = excluded.source_url,
			source_provider = excluded.source_provider,
			referer_url = excluded.referer_url,
			updated_at = excluded.updated_at`,
		id,
		movieID,
		assetType,
		sourceURL,
		sourceProvider,
		refererURL,
		nowUTC(),
		nowUTC(),
	)
	return err
}

func ensureActor(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, errors.New("empty actor name")
	}
	resolved, err := resolveActorIdentity(ctx, tx, name)
	if err == nil {
		return resolved.ID, nil
	}
	if !errors.Is(err, contracts.ErrActorNotFound) {
		return 0, err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO actors (name, normalized_name, avatar) VALUES (?, ?, '')`,
		name, NormalizeActorIdentity(name),
	)
	if err != nil {
		return 0, err
	}
	resolved, err = resolveActorIdentity(ctx, tx, name)
	if err != nil {
		return 0, err
	}
	return resolved.ID, nil
}

func ensureTag(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO tags (name, type) VALUES (?, 'nfo')`, name)
	if err != nil {
		return 0, err
	}
	return lookupTagID(ctx, tx, name, "nfo")
}

func lookupTagID(ctx context.Context, tx *sql.Tx, name, tagType string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE name = ? AND type = ?`, name, tagType).Scan(&id)
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, sql.ErrNoRows):
		return 0, fmt.Errorf("tag not found after insert: %s (%s)", name, tagType)
	default:
		return 0, err
	}
}

func lookupEntityID(ctx context.Context, tx *sql.Tx, query string, value string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, query, value).Scan(&id)
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, sql.ErrNoRows):
		return 0, fmt.Errorf("entity not found after insert: %s", value)
	default:
		return 0, err
	}
}

func coalesce(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
