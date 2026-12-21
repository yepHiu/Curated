package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/logging"
	"go.uber.org/zap"
)

var (
	// ErrMovieNotFoundForPatch is returned when PATCH targets a missing movie id.
	ErrMovieNotFoundForPatch = errors.New("movie not found")
	// ErrInvalidUserRating is returned when user rating is outside 0..5.
	ErrInvalidUserRating = errors.New("user rating must be between 0 and 5")
)

// PatchMovieUserPrefs applies a partial update to movie user preferences, user tags, and metadata tags in one transaction.
func (s *SQLiteStore) PatchMovieUserPrefs(ctx context.Context, movieID string, patch contracts.PatchMovieInput) error {
	if movieID == "" {
		return ErrMovieNotFoundForPatch
	}

	var written []string
	var sets []string
	var args []any

	if patch.Favorite != nil {
		written = append(written, "favorite")
		v := 0
		if *patch.Favorite {
			v = 1
		}
		sets = append(sets, "is_favorite = ?")
		args = append(args, v)
	}

	if patch.UserRatingSet {
		written = append(written, "userRating")
		if patch.UserRatingClear {
			sets = append(sets, "user_rating = NULL")
		} else {
			if patch.UserRating < 0 || patch.UserRating > 5 {
				return fmt.Errorf("%w: got %v", ErrInvalidUserRating, patch.UserRating)
			}
			sets = append(sets, "user_rating = ?")
			args = append(args, patch.UserRating)
		}
	}

	if patch.UserTitleSet {
		written = append(written, "userTitle")
		if patch.UserTitleClear {
			sets = append(sets, "user_title = NULL")
		} else {
			sets = append(sets, "user_title = ?")
			args = append(args, patch.UserTitle)
		}
	}
	if patch.UserStudioSet {
		written = append(written, "userStudio")
		if patch.UserStudioClear {
			sets = append(sets, "user_studio = NULL")
		} else {
			sets = append(sets, "user_studio = ?")
			args = append(args, patch.UserStudio)
		}
	}
	if patch.UserSummarySet {
		written = append(written, "userSummary")
		if patch.UserSummaryClear {
			sets = append(sets, "user_summary = NULL")
		} else {
			sets = append(sets, "user_summary = ?")
			args = append(args, patch.UserSummary)
		}
	}
	if patch.UserReleaseDateSet {
		written = append(written, "userReleaseDate")
		if patch.UserReleaseDateClear {
			sets = append(sets, "user_release_date = NULL")
		} else {
			sets = append(sets, "user_release_date = ?")
			args = append(args, patch.UserReleaseDate)
		}
	}
	if patch.UserRuntimeMinutesSet {
		written = append(written, "userRuntimeMinutes")
		if patch.UserRuntimeMinutesClear {
			sets = append(sets, "user_runtime_minutes = NULL")
		} else {
			sets = append(sets, "user_runtime_minutes = ?")
			args = append(args, patch.UserRuntimeMinutes)
		}
	}

	if patch.DirectorSet {
		written = append(written, "director")
		if patch.DirectorClear {
			sets = append(sets, "director = ''")
		} else {
			sets = append(sets, "director = ?")
			args = append(args, strings.TrimSpace(patch.Director))
		}
	}

	if len(sets) == 0 && !patch.UserTagsSet && !patch.MetadataTagsSet && !patch.ActorsSet && len(patch.ClearFields) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()
	if patch.ExpectedTitle != nil || patch.ExpectedSummary != nil {
		var title, summary string
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(TRIM(user_title), ''), title),
			COALESCE(NULLIF(TRIM(user_summary), ''), summary) FROM movies WHERE id = ?`, movieID).Scan(&title, &summary)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMovieNotFoundForPatch
		}
		if err != nil {
			return err
		}
		if (patch.ExpectedTitle != nil && *patch.ExpectedTitle != title) || (patch.ExpectedSummary != nil && *patch.ExpectedSummary != summary) {
			return ErrAIWriteConflict
		}
	}

	if patch.UserTagsSet {
		written = append(written, "userTags")
		normalized, err := NormalizeUserTagsForPatch(patch.UserTags)
		if err != nil {
			return err
		}
		currentTags, err := topicMovieInputTx(ctx, tx, movieID)
		if err != nil {
			return err
		}
		if err := recordManualTopicDecisionsTx(ctx, tx, movieID, normalized); err != nil {
			return err
		}
		if err := replaceMovieUserTagsTx(ctx, tx, movieID, normalized); err != nil {
			return err
		}
		if !sameUserTagSet(currentTags.UserTags, normalized) {
			if err := bumpUserTagRevisionTx(ctx, tx, movieID); err != nil {
				return err
			}
		}
	}

	if patch.MetadataTagsSet {
		written = append(written, "metadataTags")
		normalized, err := NormalizeUserTagsForPatch(patch.MetadataTags)
		if err != nil {
			return err
		}
		if err := replaceMovieMetadataTagsTx(ctx, tx, movieID, normalized); err != nil {
			return err
		}
	}

	if patch.ActorsSet {
		written = append(written, "actors")
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM movies WHERE id = ?`, movieID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrMovieNotFoundForPatch
			}
			return err
		}
		if err := replaceMovieActors(ctx, tx, movieID, canonicalStringSlice(patch.Actors)); err != nil {
			return err
		}
	}

	if len(sets) > 0 {
		sets = append(sets, "updated_at = ?")
		args = append(args, nowUTC())
		args = append(args, movieID)

		q := "UPDATE movies SET " + strings.Join(sets, ", ") + " WHERE id = ?"
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrMovieNotFoundForPatch
		}
	} else if patch.UserTagsSet || patch.MetadataTagsSet || patch.ActorsSet {
		// Tag/actor replace paths already verified movie exists when they ran
	}

	// Keep movie_field_ownership in sync so manual / AI display edits protect the field and bump revision.
	ts := nowUTC()
	sourceKind := "manual"
	if _, hasReceipt := ctx.Value(aiReceiptContextKey{}).(AIApplyReceiptKey); hasReceipt {
		sourceKind = "ai_translation"
	}
	syncOwnership := func(field string, isRevertToScraped bool) error {
		if isRevertToScraped {
			cur, err := getMovieFieldOwnershipTx(ctx, tx, movieID, field)
			if err != nil {
				return err
			}
			_, _, err = bumpFieldOwnershipTx(ctx, tx, movieID, field, cur.SourceKind, cur.SourceDetail, false, false, ts)
			return err
		}
		_, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, field, sourceKind, "", true, false, ts)
		return err
	}
	if patch.UserTitleSet {
		if err := syncOwnership("title", patch.UserTitleClear); err != nil {
			return err
		}
	}
	if patch.UserStudioSet {
		if err := syncOwnership("studio", patch.UserStudioClear); err != nil {
			return err
		}
	}
	if patch.UserSummarySet {
		if err := syncOwnership("summary", patch.UserSummaryClear); err != nil {
			return err
		}
	}
	if patch.UserReleaseDateSet {
		if err := syncOwnership("release_date", patch.UserReleaseDateClear); err != nil {
			return err
		}
	}
	if patch.UserRuntimeMinutesSet {
		if err := syncOwnership("runtime_minutes", patch.UserRuntimeMinutesClear); err != nil {
			return err
		}
	}
	if patch.DirectorSet {
		if err := syncOwnership("director", patch.DirectorClear || strings.TrimSpace(patch.Director) == ""); err != nil {
			return err
		}
	}
	if patch.MetadataTagsSet {
		if err := syncOwnership("metadata_tags", len(canonicalStringSlice(patch.MetadataTags)) == 0); err != nil {
			return err
		}
	}
	if patch.ActorsSet {
		if err := syncOwnership("actors", len(canonicalStringSlice(patch.Actors)) == 0); err != nil {
			return err
		}
	}
	for _, f := range patch.ClearFields {
		if !isValidMetadataField(f) {
			return fmt.Errorf("%w: %s", ErrInvalidMetadataField, f)
		}
		if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, f, "manual", "", true, true, ts); err != nil {
			return err
		}
	}

	if err := saveAIDisplayReceiptTx(ctx, tx, movieID, patch); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	logging.ForRequest(ctx, s.logger).Info("movie.preferences.saved", zap.String("movieId", movieID), zap.Strings("fields", written))
	return nil
}

func effectiveRating(metadata float64, user sql.NullFloat64) float64 {
	if user.Valid {
		return user.Float64
	}
	return metadata
}

func userRatingPtr(user sql.NullFloat64) *float64 {
	if !user.Valid {
		return nil
	}
	v := user.Float64
	return &v
}
