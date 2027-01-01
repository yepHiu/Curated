package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"curated-backend/internal/contracts"
)

// MCPMovieUserDataPatch describes one snapshot-guarded movie user-data mutation.
type MCPMovieUserDataPatch struct {
	MovieID                 string
	Favorite                *bool
	UserRatingSet           bool
	UserRatingClear         bool
	UserRating              float64
	UserTitleSet            bool
	UserTitleClear          bool
	UserTitle               string
	UserSummarySet          bool
	UserSummaryClear        bool
	UserSummary             string
	UserStudioSet           bool
	UserStudioClear         bool
	UserStudio              string
	UserReleaseDateSet      bool
	UserReleaseDateClear    bool
	UserReleaseDate         string
	UserRuntimeMinutesSet   bool
	UserRuntimeMinutesClear bool
	UserRuntimeMinutes      int
	SetUserTags             *[]string
	AddUserTags             []string
	RemoveUserTags          []string
}

// MCPSnapshotUpdateMovieUserData atomically mutates movie user preferences/tags and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotUpdateMovieUserData(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	patch MCPMovieUserDataPatch,
) (MCPSnapshotWriteReceipt, error) {
	movieID := strings.TrimSpace(patch.MovieID)
	if movieID == "" {
		return MCPSnapshotWriteReceipt{}, ErrMovieNotFoundForPatch
	}
	if patch.UserRatingSet && !patch.UserRatingClear && (patch.UserRating < 0 || patch.UserRating > 5) {
		return MCPSnapshotWriteReceipt{}, fmt.Errorf("%w: got %v", ErrInvalidUserRating, patch.UserRating)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	before, label, err := readMovieUserPrefsSnapshotTx(ctx, tx, movieID)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	after := before
	after.UserTags = append([]string{}, before.UserTags...)

	changedFields := []string{}
	if patch.Favorite != nil && *patch.Favorite != before.Favorite {
		after.Favorite = *patch.Favorite
		changedFields = append(changedFields, "favorite")
	}
	if patch.UserRatingSet {
		if patch.UserRatingClear {
			if before.UserRating != nil {
				after.UserRating = nil
				changedFields = append(changedFields, "userRating")
			}
		} else if before.UserRating == nil || *before.UserRating != patch.UserRating {
			v := patch.UserRating
			after.UserRating = &v
			changedFields = append(changedFields, "userRating")
		}
	}
	if patch.UserTitleSet {
		if patch.UserTitleClear || strings.TrimSpace(patch.UserTitle) == "" {
			if before.UserTitle != nil {
				after.UserTitle = nil
				changedFields = append(changedFields, "userTitle")
			}
		} else {
			v := strings.TrimSpace(patch.UserTitle)
			if before.UserTitle == nil || *before.UserTitle != v {
				after.UserTitle = &v
				changedFields = append(changedFields, "userTitle")
			}
		}
	}
	if patch.UserSummarySet {
		if patch.UserSummaryClear || strings.TrimSpace(patch.UserSummary) == "" {
			if before.UserSummary != nil {
				after.UserSummary = nil
				changedFields = append(changedFields, "userSummary")
			}
		} else {
			v := strings.TrimSpace(patch.UserSummary)
			if before.UserSummary == nil || *before.UserSummary != v {
				after.UserSummary = &v
				changedFields = append(changedFields, "userSummary")
			}
		}
	}
	if patch.UserStudioSet {
		if patch.UserStudioClear || strings.TrimSpace(patch.UserStudio) == "" {
			if before.UserStudio != nil {
				after.UserStudio = nil
				changedFields = append(changedFields, "userStudio")
			}
		} else {
			v := strings.TrimSpace(patch.UserStudio)
			if before.UserStudio == nil || *before.UserStudio != v {
				after.UserStudio = &v
				changedFields = append(changedFields, "userStudio")
			}
		}
	}
	if patch.UserReleaseDateSet {
		if patch.UserReleaseDateClear || strings.TrimSpace(patch.UserReleaseDate) == "" {
			if before.UserReleaseDate != nil {
				after.UserReleaseDate = nil
				changedFields = append(changedFields, "userReleaseDate")
			}
		} else {
			v := strings.TrimSpace(patch.UserReleaseDate)
			if before.UserReleaseDate == nil || *before.UserReleaseDate != v {
				after.UserReleaseDate = &v
				changedFields = append(changedFields, "userReleaseDate")
			}
		}
	}
	if patch.UserRuntimeMinutesSet {
		if patch.UserRuntimeMinutesClear || patch.UserRuntimeMinutes <= 0 {
			if before.UserRuntimeMinutes != nil {
				after.UserRuntimeMinutes = nil
				changedFields = append(changedFields, "userRuntimeMinutes")
			}
		} else if before.UserRuntimeMinutes == nil || *before.UserRuntimeMinutes != patch.UserRuntimeMinutes {
			v := patch.UserRuntimeMinutes
			after.UserRuntimeMinutes = &v
			changedFields = append(changedFields, "userRuntimeMinutes")
		}
	}

	if patch.SetUserTags != nil || len(patch.AddUserTags) > 0 || len(patch.RemoveUserTags) > 0 {
		sortedNext, err := nextMovieUserTags(before.UserTags, patch.SetUserTags, patch.AddUserTags, patch.RemoveUserTags)
		if err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		if !sameUserTagSet(before.UserTags, sortedNext) {
			after.UserTags = sortedNext
			changedFields = append(changedFields, "userTags")
		}
	}

	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		return MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityMovieUserPrefs,
			EntityID:    movieID,
			EntityLabel: label,
			Action:      "update",
			Noop:        true,
		}, nil
	}

	if err := restoreMovieUserPrefsSnapshotTx(ctx, tx, movieID, after); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	ts := nowUTC()
	for _, field := range changedFields {
		switch field {
		case "userTitle":
			if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, "title", "mcp", "", true, after.UserTitle == nil, ts); err != nil {
				return MCPSnapshotWriteReceipt{}, err
			}
		case "userSummary":
			if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, "summary", "mcp", "", true, after.UserSummary == nil, ts); err != nil {
				return MCPSnapshotWriteReceipt{}, err
			}
		case "userStudio":
			if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, "studio", "mcp", "", true, after.UserStudio == nil, ts); err != nil {
				return MCPSnapshotWriteReceipt{}, err
			}
		case "userReleaseDate":
			if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, "release_date", "mcp", "", true, after.UserReleaseDate == nil, ts); err != nil {
				return MCPSnapshotWriteReceipt{}, err
			}
		case "userRuntimeMinutes":
			if _, _, err := bumpFieldOwnershipTx(ctx, tx, movieID, "runtime_minutes", "mcp", "", true, after.UserRuntimeMinutes == nil, ts); err != nil {
				return MCPSnapshotWriteReceipt{}, err
			}
		}
	}
	summary := "updated " + strings.Join(changedFields, ", ")
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityMovieUserPrefs, movieID, label, "update", summary, before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// MCPSnapshotSetMovieComment atomically updates a movie note and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotSetMovieComment(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	movieID, body string,
) (MCPSnapshotWriteReceipt, error) {
	movieID = strings.TrimSpace(movieID)
	if movieID == "" {
		return MCPSnapshotWriteReceipt{}, ErrMovieNotFound
	}
	body = strings.TrimSpace(body)
	if utf8.RuneCountInString(body) > contracts.MaxMovieCommentRunes {
		return MCPSnapshotWriteReceipt{}, ErrMovieCommentTooLong
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	before, label, err := readMovieCommentSnapshotTx(ctx, tx, movieID)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	after := mcpCommentState{Exists: body != "", Body: body}
	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		return MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityMovieComment,
			EntityID:    movieID,
			EntityLabel: label,
			Action:      "update",
			Noop:        true,
		}, nil
	}
	if err := restoreCommentSnapshotTx(ctx, tx, "library_movie_comments", "movie_id", movieID, after); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	summary := "updated movie comment"
	if body == "" {
		summary = "cleared movie comment"
	} else if !before.Exists {
		summary = "added movie comment"
	}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityMovieComment, movieID, label, "update", summary, before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// MCPTopicUpsertInput creates or updates a library topic with snapshot protection.
type MCPTopicUpsertInput struct {
	ID          string
	Name        string
	Description *string
	Aliases     *[]string
	Hidden      *bool
}

// MCPSnapshotUpsertTopic atomically creates or updates a library topic and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotUpsertTopic(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	input MCPTopicUpsertInput,
) (contracts.LibraryTopicDTO, MCPSnapshotWriteReceipt, error) {
	id := strings.TrimSpace(input.ID)
	name := strings.TrimSpace(input.Name)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	// If ID is empty, look up an existing topic by case-insensitive name first.
	if id == "" && name != "" {
		var existingID string
		err := tx.QueryRowContext(ctx, `
			SELECT p.id FROM library_topics p
			JOIN tags t ON t.id = p.tag_id AND t.type = 'user'
			WHERE lower(t.name) = lower(?) LIMIT 1`, name,
		).Scan(&existingID)
		if err == nil {
			id = existingID
		} else if !errors.Is(err, sql.ErrNoRows) {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}
	}

	if id == "" {
		normalized, err := NormalizeUserTagsForPatch([]string{name})
		if err != nil || len(normalized) != 1 {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, ErrInvalidUserTags
		}
		name = normalized[0]

		var tagID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE type = 'user' AND lower(name) = lower(?) LIMIT 1`, name).Scan(&tagID)
		if errors.Is(err, sql.ErrNoRows) {
			res, insErr := tx.ExecContext(ctx, `INSERT INTO tags (name, type) VALUES (?, 'user')`, name)
			if insErr != nil {
				return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, insErr
			}
			tagID, err = res.LastInsertId()
			if err != nil {
				return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
			}
		} else if err != nil {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}

		topicID, err := newTopicID()
		if err != nil {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}
		desc := ""
		if input.Description != nil {
			desc = strings.TrimSpace(*input.Description)
		}
		aliases := []string{}
		if input.Aliases != nil {
			aliases = normalizeTopicAliases(*input.Aliases, name)
		}
		hidden := false
		if input.Hidden != nil {
			hidden = *input.Hidden
		}
		aliasesJSON, _ := json.Marshal(aliases)
		hiddenInt := 0
		if hidden {
			hiddenInt = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO library_topics (id, tag_id, description, aliases_json, hidden) VALUES (?, ?, ?, ?, ?)`,
			topicID, tagID, desc, string(aliasesJSON), hiddenInt,
		); err != nil {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}
		after := mcpTopicState{
			ID:          topicID,
			Name:        name,
			Description: desc,
			Aliases:     aliases,
			Hidden:      hidden,
		}
		receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityTopic, topicID, name, "create", "created topic "+name, nil, after)
		if err != nil {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}
		if err := tx.Commit(); err != nil {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}
		dto, err := s.GetLibraryTopic(ctx, topicID)
		return dto, receipt, err
	}

	before, exists, err := readTopicSnapshotTx(ctx, tx, id)
	if err != nil {
		return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if !exists {
		return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, ErrMCPSnapshotTopicNotFound
	}
	after := before
	changed := []string{}
	if name != "" && name != before.Name {
		normalized, err := NormalizeUserTagsForPatch([]string{name})
		if err != nil || len(normalized) != 1 {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, ErrInvalidUserTags
		}
		nextName := normalized[0]
		var conflicts int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM tags t
			WHERE t.type = 'user' AND lower(t.name) = lower(?) AND t.id != (SELECT tag_id FROM library_topics WHERE id = ?)`,
			nextName, id,
		).Scan(&conflicts); err != nil {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
		}
		if conflicts > 0 {
			return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, ErrMCPSnapshotTopicConflict
		}
		after.Name = nextName
		changed = append(changed, "name")
	}
	if input.Description != nil {
		d := strings.TrimSpace(*input.Description)
		if d != before.Description {
			after.Description = d
			changed = append(changed, "description")
		}
	}
	if input.Aliases != nil {
		nextAliases := normalizeTopicAliases(*input.Aliases, after.Name)
		if mustCanonicalJSON(nextAliases) != mustCanonicalJSON(before.Aliases) {
			after.Aliases = nextAliases
			changed = append(changed, "aliases")
		}
	}
	if input.Hidden != nil && *input.Hidden != before.Hidden {
		after.Hidden = *input.Hidden
		changed = append(changed, "hidden")
	}

	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		dto, err := s.GetLibraryTopic(ctx, id)
		return dto, MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityTopic,
			EntityID:    id,
			EntityLabel: before.Name,
			Action:      "update",
			Noop:        true,
		}, err
	}
	if err := restoreTopicSnapshotTx(ctx, tx, after); err != nil {
		return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	summary := "updated topic " + strings.Join(changed, ", ")
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityTopic, id, after.Name, "update", summary, before, after)
	if err != nil {
		return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.LibraryTopicDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	dto, err := s.GetLibraryTopic(ctx, id)
	return dto, receipt, err
}

func normalizeTopicAliases(raw []string, canonicalName string) []string {
	out := []string{}
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" || strings.EqualFold(trimmed, canonicalName) {
			continue
		}
		out = append(out, trimmed)
	}
	return sortedUniqueStrings(out)
}

// MCPSnapshotCreateSavedView atomically creates a saved view and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotCreateSavedView(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	id, name string,
	filters contracts.SavedViewFiltersV1,
) (contracts.SavedViewDTO, MCPSnapshotWriteReceipt, error) {
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_saved_views`).Scan(&count); err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if count >= MaxSavedViews {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, ErrSavedViewLimit
	}
	filtersJSON, err := json.Marshal(filters)
	if err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	ts := savedViewTime(now)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO library_saved_views (id, name, normalized_name, schema_version, filters_json, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, name, normalizedSavedViewName(name), contracts.SavedViewSchemaVersion, string(filtersJSON), count, ts, ts,
	); err != nil {
		if isSQLiteConstraint(err) {
			return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, ErrSavedViewNameConflict
		}
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	after := mcpSavedViewState{ID: id, Name: name, Filters: filters}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntitySavedView, id, name, "create", "created saved view "+name, nil, after)
	if err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	return contracts.SavedViewDTO{
		ID:        id,
		Name:      name,
		Filters:   filters,
		SortOrder: count,
		CreatedAt: ts,
		UpdatedAt: ts,
	}, receipt, nil
}

// MCPSnapshotUpdateSavedView atomically updates a saved view and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotUpdateSavedView(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	id string,
	name *string,
	filters *contracts.SavedViewFiltersV1,
) (contracts.SavedViewDTO, MCPSnapshotWriteReceipt, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, ErrSavedViewNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	before, exists, err := readSavedViewSnapshotTx(ctx, tx, id)
	if err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if !exists {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, ErrSavedViewNotFound
	}
	after := before
	if name != nil && strings.TrimSpace(*name) != "" {
		after.Name = strings.TrimSpace(*name)
	}
	if filters != nil {
		after.Filters = *filters
	}
	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		dto, err := s.GetSavedView(ctx, id)
		return dto, MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntitySavedView,
			EntityID:    id,
			EntityLabel: before.Name,
			Action:      "update",
			Noop:        true,
		}, err
	}
	if err := restoreSavedViewSnapshotTx(ctx, tx, after); err != nil {
		if isSQLiteConstraint(err) {
			return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, ErrSavedViewNameConflict
		}
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntitySavedView, id, after.Name, "update", "updated saved view "+after.Name, before, after)
	if err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.SavedViewDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	dto, err := s.GetSavedView(ctx, id)
	return dto, receipt, err
}

// MCPBookDataPatch extends book updates with favorite, rating, and tags under transactional snapshots.
type MCPBookDataPatch struct {
	UserTitle   *string
	Metadata    *contracts.BookMetadata
	Favorite    *bool
	RatingSet   bool
	RatingClear bool
	Rating      float64
	SetTags     *[]string
	AddTags     []string
	RemoveTags  []string
}

// MCPSnapshotUpdateBookMetadata atomically updates a comic or photo book's user title and/or structured metadata.
func (s *SQLiteStore) MCPSnapshotUpdateBookMetadata(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	kind, bookID string,
	userTitle *string,
	metadata *contracts.BookMetadata,
) (MCPSnapshotWriteReceipt, error) {
	return s.MCPSnapshotUpdateBookData(ctx, wctx, kind, bookID, MCPBookDataPatch{
		UserTitle: userTitle,
		Metadata:  metadata,
	})
}

// MCPSnapshotUpdateBookData atomically updates a comic or photo book's title, metadata, favorite, rating, and tags.
func (s *SQLiteStore) MCPSnapshotUpdateBookData(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	kind, bookID string,
	patch MCPBookDataPatch,
) (MCPSnapshotWriteReceipt, error) {
	bookID = strings.TrimSpace(bookID)
	entityType := MCPSnapshotEntityComicBook
	if kind == "photo" {
		entityType = MCPSnapshotEntityPhotoBook
	} else if kind != "comic" {
		return MCPSnapshotWriteReceipt{}, fmt.Errorf("invalid book kind %q", kind)
	}
	if patch.RatingSet && !patch.RatingClear && (patch.Rating < 0 || patch.Rating > 5) {
		return MCPSnapshotWriteReceipt{}, fmt.Errorf("%w: got %v", ErrInvalidUserRating, patch.Rating)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	before, label, err := readBookSnapshotTx(ctx, tx, kind, bookID)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	after := before
	if before.IsFavorite != nil {
		v := *before.IsFavorite
		after.IsFavorite = &v
	}
	if before.Rating != nil {
		v := *before.Rating
		after.Rating = &v
	}
	after.Tags = append([]string{}, before.Tags...)
	changed := []string{}
	if patch.UserTitle != nil {
		trimmed := strings.TrimSpace(*patch.UserTitle)
		if trimmed != before.UserTitle {
			after.UserTitle = trimmed
			changed = append(changed, "userTitle")
		}
	}
	if patch.Metadata != nil {
		if mustCanonicalJSON(*patch.Metadata) != mustCanonicalJSON(before.Metadata) {
			after.Metadata = *patch.Metadata
			changed = append(changed, "metadata")
			if patch.UserTitle == nil && strings.TrimSpace(patch.Metadata.TranslatedTitle) != "" && after.UserTitle == "" {
				after.UserTitle = strings.TrimSpace(patch.Metadata.TranslatedTitle)
				changed = append(changed, "userTitle")
			}
		}
	}
	if patch.Favorite != nil {
		cur := before.IsFavorite != nil && *before.IsFavorite
		if *patch.Favorite != cur {
			v := *patch.Favorite
			after.IsFavorite = &v
			changed = append(changed, "favorite")
		}
	}
	if patch.RatingSet {
		if patch.RatingClear {
			if before.Rating != nil {
				after.Rating = nil
				changed = append(changed, "rating")
			}
		} else if before.Rating == nil || *before.Rating != patch.Rating {
			v := patch.Rating
			after.Rating = &v
			changed = append(changed, "rating")
		}
	}
	if patch.SetTags != nil || len(patch.AddTags) > 0 || len(patch.RemoveTags) > 0 {
		nextTags, err := nextMovieUserTags(before.Tags, patch.SetTags, patch.AddTags, patch.RemoveTags)
		if err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		if mustCanonicalJSON(nextTags) != mustCanonicalJSON(before.Tags) {
			after.Tags = nextTags
			changed = append(changed, "tags")
		}
	}
	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		return MCPSnapshotWriteReceipt{
			EntityType:  entityType,
			EntityID:    bookID,
			EntityLabel: label,
			Action:      "update",
			Noop:        true,
		}, nil
	}
	if kind == "photo" && patch.Metadata != nil {
		if _, err := linkPhotoCredits(ctx, tx, bookID, after.Metadata.Models, "mcp"); err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
	}
	if err := restoreBookSnapshotTx(ctx, tx, kind, bookID, after); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	summary := fmt.Sprintf("updated %s %s", kind, strings.Join(changed, ", "))
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, entityType, bookID, label, "update", summary, before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// MCPSnapshotUpdateCuratedFrameTags atomically updates curated frame tags with snapshot rollback.
func (s *SQLiteStore) MCPSnapshotUpdateCuratedFrameTags(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	frameID string,
	setTags *[]string,
	addTags, removeTags []string,
) (MCPSnapshotWriteReceipt, error) {
	frameID = strings.TrimSpace(frameID)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	before, label, err := readCuratedFrameTagsSnapshotTx(ctx, tx, frameID)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	nextTags, err := nextMovieUserTags(before.Tags, setTags, addTags, removeTags)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	after := mcpCuratedFrameTagsState{Tags: sortedUniqueStrings(nextTags)}
	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		return MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityCuratedFrame,
			EntityID:    frameID,
			EntityLabel: label,
			Action:      "update",
			Noop:        true,
		}, nil
	}
	if err := restoreCuratedFrameTagsSnapshotTx(ctx, tx, frameID, after); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityCuratedFrame, frameID, label, "update", "updated frame tags", before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// MCPSnapshotAddWishlistItem adds a wishlist item and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotAddWishlistItem(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	code, sourceURL, note string,
) (contracts.WishlistItemDTO, MCPSnapshotWriteReceipt, error) {
	id, created, err := s.AddWishlist(ctx, code, sourceURL)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	note = strings.TrimSpace(note)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()
	before := mcpWishlistItemState{Exists: false}
	if !created {
		before, err = readWishlistSnapshotTx(ctx, tx, id)
		if err != nil {
			return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
		}
	}
	if note != "" && (!created && before.Note != note || created) {
		if utf8.RuneCountInString(note) > 2000 {
			return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, fmt.Errorf("note too long")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE wishlist_items SET note = ?, version = version + 1, updated_at = ? WHERE id = ?`, note, nowUTC(), id); err != nil {
			return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
		}
	}
	after, err := readWishlistSnapshotTx(ctx, tx, id)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if !created && mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		_ = tx.Rollback()
		item, err := s.GetWishlist(ctx, id)
		return item, MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityWishlistItem,
			EntityID:    id,
			EntityLabel: after.Code,
			Action:      "update",
			Noop:        true,
		}, err
	}
	action := "update"
	summary := "updated wishlist item"
	if created {
		action = "create"
		summary = "added wishlist item " + after.Code
	}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityWishlistItem, id, after.Code, action, summary, before, after)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	_ = s.ReconcileWishlist(ctx)
	item, err := s.GetWishlist(ctx, id)
	return item, receipt, err
}

// MCPSnapshotUpdateWishlistItem updates note/completed on a wishlist item with snapshot rollback.
func (s *SQLiteStore) MCPSnapshotUpdateWishlistItem(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	itemID string,
	note *string,
	completed *bool,
) (contracts.WishlistItemDTO, MCPSnapshotWriteReceipt, error) {
	itemID = strings.TrimSpace(itemID)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()
	before, err := readWishlistSnapshotTx(ctx, tx, itemID)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if !before.Exists {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, sql.ErrNoRows
	}
	after := before
	if note != nil {
		trimmed := strings.TrimSpace(*note)
		if utf8.RuneCountInString(trimmed) > 2000 {
			return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, fmt.Errorf("note too long")
		}
		after.Note = trimmed
	}
	if completed != nil {
		after.Completed = *completed
	}
	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		_ = tx.Rollback()
		item, err := s.GetWishlist(ctx, itemID)
		return item, MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityWishlistItem,
			EntityID:    itemID,
			EntityLabel: before.Code,
			Action:      "update",
			Noop:        true,
		}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE wishlist_items SET note = ?, completed = ?, version = version + 1, updated_at = ? WHERE id = ?`,
		after.Note, boolToInt(after.Completed), nowUTC(), itemID,
	); err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityWishlistItem, itemID, before.Code, "update", "updated wishlist item", before, after)
	if err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.WishlistItemDTO{}, MCPSnapshotWriteReceipt{}, err
	}
	item, err := s.GetWishlist(ctx, itemID)
	return item, receipt, err
}

// MCPSnapshotRecordRecommendationFeedback records a snapshot entry for a newly created recommendation feedback row.
func (s *SQLiteStore) MCPSnapshotRecordRecommendationFeedback(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	record contracts.RecommendationFeedbackDTO,
) (MCPSnapshotWriteReceipt, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()
	before := mcpRecommendationFeedbackState{Exists: false}
	after, err := readRecommendationFeedbackSnapshotTx(ctx, tx, record.ID)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	if !after.Exists {
		return MCPSnapshotWriteReceipt{}, nil
	}
	label := record.Action + ":" + record.TargetType + ":" + record.TargetValue
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityRecommendationFeedback, record.ID, label, "create", "submitted recommendation feedback", before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// MCPSnapshotSetBookComment atomically updates a comic or photo book comment and records a reversible snapshot.
func (s *SQLiteStore) MCPSnapshotSetBookComment(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	kind, bookID, body string,
) (MCPSnapshotWriteReceipt, error) {
	bookID = strings.TrimSpace(bookID)
	body = strings.TrimSpace(body)
	if utf8.RuneCountInString(body) > contracts.MaxBookCommentRunes {
		return MCPSnapshotWriteReceipt{}, ErrBookCommentTooLong
	}
	entityType, table, idCol := MCPSnapshotEntityComicComment, "comic_book_comments", "comic_id"
	if kind == "photo" {
		entityType, table, idCol = MCPSnapshotEntityPhotoComment, "photo_book_comments", "photo_id"
	} else if kind != "comic" {
		return MCPSnapshotWriteReceipt{}, fmt.Errorf("invalid book kind %q", kind)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	before, label, err := readBookCommentSnapshotTx(ctx, tx, kind, bookID)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	after := mcpCommentState{Exists: body != "", Body: body}
	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		return MCPSnapshotWriteReceipt{
			EntityType:  entityType,
			EntityID:    bookID,
			EntityLabel: label,
			Action:      "update",
			Noop:        true,
		}, nil
	}
	if err := restoreCommentSnapshotTx(ctx, tx, table, idCol, bookID, after); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	summary := fmt.Sprintf("updated %s comment", kind)
	if body == "" {
		summary = fmt.Sprintf("cleared %s comment", kind)
	}
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, entityType, bookID, label, "update", summary, before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// MCPActorDataPatch describes one snapshot-guarded update to an actor's user tags and/or external links.
type MCPActorDataPatch struct {
	ActorID     string
	Name        string
	SetTags     *[]string
	AddTags     []string
	RemoveTags  []string
	SetLinks    *[]string
	AddLinks    []string
	RemoveLinks []string
}

// MCPSnapshotUpdateActorData atomically updates an actor's user tags and external links with snapshot protection.
func (s *SQLiteStore) MCPSnapshotUpdateActorData(
	ctx context.Context,
	wctx MCPSnapshotWriteContext,
	patch MCPActorDataPatch,
) (MCPSnapshotWriteReceipt, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if patch.ActorID != "" && strings.TrimSpace(patch.Name) == "" {
		if err = tx.QueryRowContext(ctx, "SELECT name FROM actors WHERE id=?", patch.ActorID).Scan(&patch.Name); err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
	}
	before, actorID, err := readActorDataSnapshotTx(ctx, tx, patch.Name)
	if err == nil && patch.ActorID != "" && fmt.Sprint(actorID) != patch.ActorID {
		return MCPSnapshotWriteReceipt{}, contracts.ErrActorNotFound
	}
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	after := before
	after.UserTags = append([]string{}, before.UserTags...)
	after.ExternalLinks = append([]string{}, before.ExternalLinks...)
	changed := []string{}

	if patch.SetTags != nil || len(patch.AddTags) > 0 || len(patch.RemoveTags) > 0 {
		candidate := append([]string{}, before.UserTags...)
		if patch.SetTags != nil {
			candidate = append([]string{}, (*patch.SetTags)...)
		}
		if len(patch.AddTags) > 0 {
			candidate = append(candidate, patch.AddTags...)
		}
		if len(patch.RemoveTags) > 0 {
			rm := map[string]bool{}
			for _, r := range patch.RemoveTags {
				rm[strings.TrimSpace(r)] = true
			}
			next := make([]string, 0, len(candidate))
			for _, t := range candidate {
				if !rm[strings.TrimSpace(t)] {
					next = append(next, t)
				}
			}
			candidate = next
		}
		normalized, err := NormalizeUserTagsForPatch(candidate)
		if err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		sortedNext := sortedUniqueStrings(normalized)
		if !sameUserTagSet(before.UserTags, sortedNext) {
			after.UserTags = sortedNext
			changed = append(changed, "userTags")
		}
	}

	if patch.SetLinks != nil || len(patch.AddLinks) > 0 || len(patch.RemoveLinks) > 0 {
		candidate := append([]string{}, before.ExternalLinks...)
		if patch.SetLinks != nil {
			candidate = append([]string{}, (*patch.SetLinks)...)
		}
		if len(patch.AddLinks) > 0 {
			candidate = append(candidate, patch.AddLinks...)
		}
		if len(patch.RemoveLinks) > 0 {
			rm := map[string]bool{}
			for _, r := range patch.RemoveLinks {
				rm[strings.TrimSpace(r)] = true
			}
			next := make([]string, 0, len(candidate))
			for _, u := range candidate {
				if !rm[strings.TrimSpace(u)] {
					next = append(next, u)
				}
			}
			candidate = next
		}
		normalized, err := NormalizeActorExternalLinksForPatch(candidate)
		if err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		if mustCanonicalJSON(normalized) != mustCanonicalJSON(before.ExternalLinks) {
			after.ExternalLinks = normalized
			changed = append(changed, "externalLinks")
		}
	}

	if mustCanonicalJSON(before) == mustCanonicalJSON(after) {
		return MCPSnapshotWriteReceipt{
			EntityType:  MCPSnapshotEntityActorData,
			EntityID:    before.Name,
			EntityLabel: before.Name,
			Action:      "update",
			Noop:        true,
		}, nil
	}
	if err := restoreActorDataSnapshotTx(ctx, tx, actorID, after, "mcp"); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	summary := "updated actor " + strings.Join(changed, ", ")
	receipt, err := ensureSnapshotBatchAndRecordTx(ctx, tx, wctx, MCPSnapshotEntityActorData, before.Name, before.Name, "update", summary, before, after)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return receipt, tx.Commit()
}

// nextMovieUserTags applies set, add and remove in snapshot-write order for both preview and apply.
func nextMovieUserTags(before []string, set *[]string, add, remove []string) ([]string, error) {
	candidate := append([]string{}, before...)
	if set != nil {
		candidate = append([]string{}, (*set)...)
	}
	if len(add) > 0 {
		candidate = append(candidate, add...)
	}
	if len(remove) > 0 {
		removeSet := map[string]bool{}
		for _, r := range remove {
			removeSet[strings.TrimSpace(r)] = true
		}
		filtered := make([]string, 0, len(candidate))
		for _, tag := range candidate {
			if !removeSet[strings.TrimSpace(tag)] {
				filtered = append(filtered, tag)
			}
		}
		candidate = filtered
	}
	normalized, err := NormalizeUserTagsForPatch(candidate)
	if err != nil {
		return nil, err
	}
	return sortedUniqueStrings(normalized), nil
}
