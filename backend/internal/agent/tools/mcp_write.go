package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

const (
	MCPBeginChangeBatchName     = "changes_begin_batch"
	MCPEndChangeBatchName       = "changes_end_batch"
	MCPUpdateMovieUserDataName  = "movies_update"
	MCPSetMovieCommentName      = "movies_set_comment"
	MCPUpsertTopicName          = "topics_upsert"
	MCPUpdateMovieTopicsName    = "movies_batch_set_topics"
	MCPCreateSavedViewName      = "views_create"
	MCPUpdateSavedViewName      = "views_update"
	MCPUpdateComicMetadataName  = "comics_update"
	MCPSetComicCommentName      = "comics_set_comment"
	MCPUpdatePhotoMetadataName  = "photos_update"
	MCPSetPhotoCommentName      = "photos_set_comment"
	MCPUpdateActorDataName      = "actors_update"
)

// MCPSnapshotWriter is the transactional snapshot-backed write surface exposed strictly to ChannelMCP.
// Implemented by app.App.
type MCPSnapshotWriter interface {
	MCPBeginChangeBatch(ctx context.Context, sessionID, title string) (contracts.MCPSnapshotBatchDTO, error)
	MCPEndChangeBatch(ctx context.Context, sessionID, batchID string) (contracts.MCPSnapshotBatchDTO, error)
	MCPUpdateMovieUserData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, patch storage.MCPMovieUserDataPatch) (storage.MCPSnapshotWriteReceipt, error)
	MCPSetMovieComment(ctx context.Context, wctx storage.MCPSnapshotWriteContext, movieID, body string) (storage.MCPSnapshotWriteReceipt, error)
	MCPUpsertTopic(ctx context.Context, wctx storage.MCPSnapshotWriteContext, input storage.MCPTopicUpsertInput) (contracts.LibraryTopicDTO, storage.MCPSnapshotWriteReceipt, error)
	MCPCreateSavedView(ctx context.Context, wctx storage.MCPSnapshotWriteContext, name string, filters contracts.SavedViewFiltersV1) (contracts.SavedViewDTO, storage.MCPSnapshotWriteReceipt, error)
	MCPUpdateSavedView(ctx context.Context, wctx storage.MCPSnapshotWriteContext, id string, name *string, filters *contracts.SavedViewFiltersV1) (contracts.SavedViewDTO, storage.MCPSnapshotWriteReceipt, error)
	MCPUpdateComicMetadata(ctx context.Context, wctx storage.MCPSnapshotWriteContext, comicID string, userTitle *string, metadata *contracts.BookMetadata) (storage.MCPSnapshotWriteReceipt, error)
	MCPSetComicComment(ctx context.Context, wctx storage.MCPSnapshotWriteContext, comicID, body string) (storage.MCPSnapshotWriteReceipt, error)
	MCPUpdatePhotoMetadata(ctx context.Context, wctx storage.MCPSnapshotWriteContext, photoID string, userTitle *string, metadata *contracts.BookMetadata) (storage.MCPSnapshotWriteReceipt, error)
	MCPSetPhotoComment(ctx context.Context, wctx storage.MCPSnapshotWriteContext, photoID, body string) (storage.MCPSnapshotWriteReceipt, error)
	MCPUpdateActorData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, patch storage.MCPActorDataPatch) (storage.MCPSnapshotWriteReceipt, error)
}

// RegisterMCPWriteTools registers snapshot-guarded non-destructive write tools restricted to ChannelMCP.
func RegisterMCPWriteTools(reg *core.Registry, w MCPSnapshotWriter) error {
	if w == nil {
		return nil
	}
	defs := []core.ToolDefinition{
		mcpBeginChangeBatchTool(w),
		mcpEndChangeBatchTool(w),
		mcpUpdateMovieUserDataTool(w),
		mcpSetMovieCommentTool(w),
		mcpUpsertTopicTool(w),
		mcpUpdateMovieTopicsTool(w),
		mcpCreateSavedViewTool(w),
		mcpUpdateSavedViewTool(w),
		mcpUpdateComicMetadataTool(w),
		mcpSetComicCommentTool(w),
		mcpUpdatePhotoMetadataTool(w),
		mcpSetPhotoCommentTool(w),
		mcpUpdateActorDataTool(w),
	}
	for _, def := range defs {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}

func mcpWriteCtx(call core.Call, batchID string) storage.MCPSnapshotWriteContext {
	return storage.MCPSnapshotWriteContext{
		SessionID: call.SessionID,
		BatchID:   strings.TrimSpace(batchID),
		ToolName:  call.Name,
	}
}

func mapMCPWriteErr(err error) core.Result {
	switch {
	case errors.Is(err, storage.ErrMCPSnapshotBatchNotFound):
		return mcpErr(core.ErrCodeNotFound, err.Error(), "Use changes_list to find an open batchId.")
	case errors.Is(err, storage.ErrMCPSnapshotBatchLimit):
		return mcpErr("AI_RATE_LIMITED", err.Error(), "Close the current batch with changes_end_batch and start a new one.")
	case errors.Is(err, storage.ErrMovieNotFound), errors.Is(err, storage.ErrMovieNotFoundForPatch),
		errors.Is(err, storage.ErrComicBookNotFound), errors.Is(err, storage.ErrPhotoBookNotFound),
		errors.Is(err, storage.ErrSavedViewNotFound), errors.Is(err, storage.ErrMCPSnapshotTopicNotFound),
		errors.Is(err, contracts.ErrActorNotFound):
		return mcpErr(core.ErrCodeNotFound, err.Error(), "Resolve the entity ID before retrying.")
	case errors.Is(err, ErrComicLibraryDisabled):
		return mcpErr(contracts.ErrorCodeComicLibraryDisabled, err.Error(), "Enable the comic library Beta in Curated Settings.")
	case errors.Is(err, ErrPhotoLibraryDisabled):
		return mcpErr(contracts.ErrorCodePhotoLibraryDisabled, err.Error(), "Enable the photo library Beta in Curated Settings.")
	case errors.Is(err, storage.ErrInvalidUserRating), errors.Is(err, storage.ErrInvalidUserTags),
		errors.Is(err, storage.ErrMovieCommentTooLong), errors.Is(err, storage.ErrBookCommentTooLong),
		errors.Is(err, storage.ErrSavedViewNameConflict), errors.Is(err, storage.ErrSavedViewLimit),
		errors.Is(err, storage.ErrMCPSnapshotTopicConflict):
		return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Adjust argument values to satisfy validation constraints.")
	default:
		return mcpErr(core.ErrCodeInternal, err.Error(), "Inspect arguments or retry shortly.")
	}
}

func mcpBeginChangeBatchTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"title": strField("Short descriptive title for this batch of changes (shown in Curated snapshot rollback UI)"),
	}, "title")
	return core.ToolDefinition{
		Name:         MCPBeginChangeBatchName,
		Description:  "Start a named snapshot change batch so subsequent Tier 1 writes are grouped together for diff review and one-click rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				Title string `json:"title"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Pass a non-empty title string."), nil
			}
			batch, err := w.MCPBeginChangeBatch(ctx, call.SessionID, args.Title)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: batch}, nil
		},
	}
}

func mcpEndChangeBatchTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"batchId": strField("Optional batchId to close; defaults to the active open batch for this MCP session"),
	})
	return core.ToolDefinition{
		Name:         MCPEndChangeBatchName,
		Description:  "Close the active snapshot change batch and return its summary.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Pass a valid batchId or omit it."), nil
			}
			batch, err := w.MCPEndChangeBatch(ctx, call.SessionID, args.BatchID)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: batch}, nil
		},
	}
}

func mcpUpdateMovieUserDataTool(w MCPSnapshotWriter) core.ToolDefinition {
	strList := core.Schema{Type: "array", Items: &core.Schema{Type: "string"}, MaxItems: 64}
	schema := object(map[string]core.Schema{
		"movieId":                 strField("Local movie id"),
		"batchId":                 strField("Optional snapshot batchId from changes_begin_batch"),
		"favorite":                {Type: "boolean", Description: "Set favorite flag"},
		"userRating":              numField("Personal rating from 0 to 5", 0, 5),
		"clearUserRating":         {Type: "boolean", Description: "Clear personal rating"},
		"userTitle":               strField("Personal display title override (never alters scraped title)"),
		"clearUserTitle":          {Type: "boolean", Description: "Clear personal display title override"},
		"userSummary":             strField("Personal display summary override (never alters scraped summary)"),
		"clearUserSummary":        {Type: "boolean", Description: "Clear personal summary override"},
		"userStudio":              strField("Personal studio override"),
		"clearUserStudio":         {Type: "boolean", Description: "Clear personal studio override"},
		"userReleaseDate":         strField("Personal release date override (YYYY-MM-DD)"),
		"clearUserReleaseDate":    {Type: "boolean", Description: "Clear personal release date override"},
		"userRuntimeMinutes":      {Type: "integer", Description: "Personal runtime override in minutes"},
		"clearUserRuntimeMinutes": {Type: "boolean", Description: "Clear personal runtime override"},
		"setUserTags":             strList,
		"addUserTags":             strList,
		"removeUserTags":          strList,
	}, "movieId")
	return core.ToolDefinition{
		Name:         MCPUpdateMovieUserDataName,
		Description:  "Update user-owned fields on one movie (favorite, personal rating, display overrides, user tags) with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				MovieID                 string    `json:"movieId"`
				BatchID                 string    `json:"batchId"`
				Favorite                *bool     `json:"favorite"`
				UserRating              *float64  `json:"userRating"`
				ClearUserRating         bool      `json:"clearUserRating"`
				UserTitle               *string   `json:"userTitle"`
				ClearUserTitle          bool      `json:"clearUserTitle"`
				UserSummary             *string   `json:"userSummary"`
				ClearUserSummary        bool      `json:"clearUserSummary"`
				UserStudio              *string   `json:"userStudio"`
				ClearUserStudio         bool      `json:"clearUserStudio"`
				UserReleaseDate         *string   `json:"userReleaseDate"`
				ClearUserReleaseDate    bool      `json:"clearUserReleaseDate"`
				UserRuntimeMinutes      *int      `json:"userRuntimeMinutes"`
				ClearUserRuntimeMinutes bool      `json:"clearUserRuntimeMinutes"`
				SetUserTags             *[]string `json:"setUserTags"`
				AddUserTags             []string  `json:"addUserTags"`
				RemoveUserTags          []string  `json:"removeUserTags"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check field types against inputSchema."), nil
			}
			patch := storage.MCPMovieUserDataPatch{
				MovieID:        args.MovieID,
				Favorite:       args.Favorite,
				SetUserTags:    args.SetUserTags,
				AddUserTags:    args.AddUserTags,
				RemoveUserTags: args.RemoveUserTags,
			}
			if args.ClearUserRating {
				patch.UserRatingSet, patch.UserRatingClear = true, true
			} else if args.UserRating != nil {
				patch.UserRatingSet, patch.UserRating = true, *args.UserRating
			}
			if args.ClearUserTitle {
				patch.UserTitleSet, patch.UserTitleClear = true, true
			} else if args.UserTitle != nil {
				patch.UserTitleSet, patch.UserTitle = true, *args.UserTitle
			}
			if args.ClearUserSummary {
				patch.UserSummarySet, patch.UserSummaryClear = true, true
			} else if args.UserSummary != nil {
				patch.UserSummarySet, patch.UserSummary = true, *args.UserSummary
			}
			if args.ClearUserStudio {
				patch.UserStudioSet, patch.UserStudioClear = true, true
			} else if args.UserStudio != nil {
				patch.UserStudioSet, patch.UserStudio = true, *args.UserStudio
			}
			if args.ClearUserReleaseDate {
				patch.UserReleaseDateSet, patch.UserReleaseDateClear = true, true
			} else if args.UserReleaseDate != nil {
				patch.UserReleaseDateSet, patch.UserReleaseDate = true, *args.UserReleaseDate
			}
			if args.ClearUserRuntimeMinutes {
				patch.UserRuntimeMinutesSet, patch.UserRuntimeMinutesClear = true, true
			} else if args.UserRuntimeMinutes != nil {
				patch.UserRuntimeMinutesSet, patch.UserRuntimeMinutes = true, *args.UserRuntimeMinutes
			}
			receipt, err := w.MCPUpdateMovieUserData(ctx, mcpWriteCtx(call, args.BatchID), patch)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpSetMovieCommentTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"movieId": strField("Local movie id"),
		"body":    strField("Comment text; empty string clears the note (reversible via snapshot)"),
		"batchId": strField("Optional snapshot batchId"),
	}, "movieId", "body")
	return core.ToolDefinition{
		Name:         MCPSetMovieCommentName,
		Description:  "Create, replace, or clear the personal note/comment on one movie with automatic snapshot rollback support.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				MovieID string `json:"movieId"`
				Body    string `json:"body"`
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Pass movieId and body strings."), nil
			}
			receipt, err := w.MCPSetMovieComment(ctx, mcpWriteCtx(call, args.BatchID), args.MovieID, args.Body)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpUpsertTopicTool(w MCPSnapshotWriter) core.ToolDefinition {
	strList := core.Schema{Type: "array", Items: &core.Schema{Type: "string"}, MaxItems: 32}
	schema := object(map[string]core.Schema{
		"id":          strField("Existing topic id to update; omit to create or match by name"),
		"name":        strField("Topic name (required when creating; renames when provided with id)"),
		"description": strField("Topic description"),
		"aliases":     strList,
		"hidden":      {Type: "boolean", Description: "Whether the topic is hidden from homepage shelves"},
		"batchId":     strField("Optional snapshot batchId"),
	})
	return core.ToolDefinition{
		Name:         MCPUpsertTopicName,
		Description:  "Create a new library topic or update an existing topic's name, description, aliases, or hidden state with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ID          string    `json:"id"`
				Name        string    `json:"name"`
				Description *string   `json:"description"`
				Aliases     *[]string `json:"aliases"`
				Hidden      *bool     `json:"hidden"`
				BatchID     string    `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check field types against inputSchema."), nil
			}
			if strings.TrimSpace(args.ID) == "" && strings.TrimSpace(args.Name) == "" {
				return mcpErr(core.ErrCodeInvalidArgs, "id or name is required", "Provide either an existing topic id or a new topic name."), nil
			}
			topic, receipt, err := w.MCPUpsertTopic(ctx, mcpWriteCtx(call, args.BatchID), storage.MCPTopicUpsertInput{
				ID:          args.ID,
				Name:        args.Name,
				Description: args.Description,
				Aliases:     args.Aliases,
				Hidden:      args.Hidden,
			})
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: map[string]any{"topic": topic, "snapshot": receipt}}, nil
		},
	}
}

func mcpUpdateMovieTopicsTool(w MCPSnapshotWriter) core.ToolDefinition {
	strList := core.Schema{Type: "array", Items: &core.Schema{Type: "string"}, MaxItems: 32}
	schema := object(map[string]core.Schema{
		"movieId":             strField("Single movie id (optional if movieIds is provided)"),
		"movieIds":            {Type: "array", Items: &core.Schema{Type: "string"}, MinItems: 1, MaxItems: 50, Description: "Batch of up to 50 movie IDs"},
		"addTopics":           strList,
		"removeTopics":        strList,
		"setTopics":           strList,
		"createMissingTopics": {Type: "boolean", Description: "When true, automatically register missing topic names in library_topics before tagging"},
		"dryRun":              {Type: "boolean", Description: "When true, preview which movies would change without writing anything"},
		"batchId":             strField("Optional snapshot batchId"),
	})
	return core.ToolDefinition{
		Name:         MCPUpdateMovieTopicsName,
		Description:  "Assign, remove, or replace topic/user tags on 1 to 50 movies inside a snapshot batch. Supports dryRun=true to preview changes without mutating data.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				MovieID             string    `json:"movieId"`
				MovieIDs            []string  `json:"movieIds"`
				AddTopics           []string  `json:"addTopics"`
				RemoveTopics        []string  `json:"removeTopics"`
				SetTopics           *[]string `json:"setTopics"`
				CreateMissingTopics bool      `json:"createMissingTopics"`
				DryRun              bool      `json:"dryRun"`
				BatchID             string    `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check field types against inputSchema."), nil
			}
			targetIDs := make([]string, 0, len(args.MovieIDs)+1)
			seen := map[string]bool{}
			for _, raw := range append([]string{args.MovieID}, args.MovieIDs...) {
				id := strings.TrimSpace(raw)
				if id == "" || seen[id] {
					continue
				}
				seen[id] = true
				targetIDs = append(targetIDs, id)
			}
			if len(targetIDs) == 0 {
				return mcpErr(core.ErrCodeInvalidArgs, "movieId or movieIds is required", "Provide one movieId or up to 50 movieIds."), nil
			}
			if len(targetIDs) > 50 {
				return mcpErr(core.ErrCodeInvalidArgs, "too many movieIds (max 50)", "Split into batches of at most 50 movie IDs."), nil
			}
			if args.SetTopics == nil && len(args.AddTopics) == 0 && len(args.RemoveTopics) == 0 {
				return mcpErr(core.ErrCodeInvalidArgs, "at least one of setTopics, addTopics, or removeTopics is required", "Specify what topic operation to apply."), nil
			}

			if args.DryRun {
				capQ, ok := w.(MCPExtendedCapabilities)
				if ok {
					preview, err := capQ.MCPPreviewMovieTopicChanges(ctx, targetIDs, args.SetTopics, args.AddTopics, args.RemoveTopics)
					if err != nil {
						return mapMCPWriteErr(err), nil
					}
					return core.Result{OK: true, Data: map[string]any{
						"dryRun":           true,
						"wouldChangeCount": len(preview.Changed),
						"wouldChangeIds":   preview.Changed,
						"unchangedCount":   len(preview.Unchanged),
						"unchangedIds":     preview.Unchanged,
						"missingCount":     len(preview.Missing),
						"missingIds":       preview.Missing,
					}}, nil
				}
				return core.Result{OK: true, Data: map[string]any{"dryRun": true, "movieIds": targetIDs}}, nil
			}

			wctx := mcpWriteCtx(call, args.BatchID)
			createdTopics := []contracts.LibraryTopicDTO{}
			if args.CreateMissingTopics {
				toEnsure := append([]string{}, args.AddTopics...)
				if args.SetTopics != nil {
					toEnsure = append(toEnsure, (*args.SetTopics)...)
				}
				for _, topicName := range toEnsure {
					trimmed := strings.TrimSpace(topicName)
					if trimmed == "" {
						continue
					}
					topic, r, err := w.MCPUpsertTopic(ctx, wctx, storage.MCPTopicUpsertInput{Name: trimmed})
					if err != nil {
						return mapMCPWriteErr(err), nil
					}
					if r.BatchID != "" {
						wctx.BatchID = r.BatchID
					}
					if !r.Noop {
						createdTopics = append(createdTopics, topic)
					}
				}
			}

			receipts := make([]storage.MCPSnapshotWriteReceipt, 0, len(targetIDs))
			changedCount := 0
			noopCount := 0
			missingIDs := []string{}
			for _, id := range targetIDs {
				receipt, err := w.MCPUpdateMovieUserData(ctx, wctx, storage.MCPMovieUserDataPatch{
					MovieID:        id,
					SetUserTags:    args.SetTopics,
					AddUserTags:    args.AddTopics,
					RemoveUserTags: args.RemoveTopics,
				})
				if err != nil {
					if errors.Is(err, storage.ErrMovieNotFound) || errors.Is(err, storage.ErrMovieNotFoundForPatch) {
						missingIDs = append(missingIDs, id)
						continue
					}
					return mapMCPWriteErr(err), nil
				}
				if receipt.BatchID != "" {
					wctx.BatchID = receipt.BatchID
				}
				if receipt.Noop {
					noopCount++
				} else {
					changedCount++
				}
				receipts = append(receipts, receipt)
			}
			return core.Result{OK: true, Data: map[string]any{
				"batchId":       wctx.BatchID,
				"changedCount":  changedCount,
				"noopCount":     noopCount,
				"missingIds":    missingIDs,
				"createdTopics": createdTopics,
				"snapshots":     receipts,
			}}, nil
		},
	}
}

// mcpSavedViewFiltersSchema matches contracts.SavedViewFiltersV1 JSON fields and NormalizeSavedViewFilters rules exactly.
func mcpSavedViewFiltersSchema() core.Schema {
	return object(map[string]core.Schema{
		"schemaVersion":   {Type: "integer", Description: "Always 1"},
		"mode":            {Type: "string", Enum: []string{"library", "fc2", "favorites", "recent", "tags", "trash"}, Description: "Browse mode"},
		"q":               strField("Optional search query"),
		"tag":             strField("Comma-separated exact tags (AND)"),
		"actor":           strField("Comma-separated exact actor names (AND)"),
		"studio":          strField("Comma-separated studio names (OR)"),
		"tab":             {Type: "string", Enum: []string{"all", "new", "top-rated"}},
		"playState":       {Type: "string", Enum: []string{"all", "unwatched", "in-progress", "completed"}},
		"favoriteOnly":    {Type: "boolean", Description: "Restrict to favorite movies"},
		"userRating":      numField("Minimum local user rating (0-5)", 0, 5),
		"unrated":         {Type: "boolean", Description: "Only unrated movies"},
		"resolution":      strField("Normalized resolution e.g. 4k, 1080p, 720p, 480p"),
		"addedWithinDays": intField("Only movies added within the last N days", 0, 3650),
		"year":            strField("4-digit release year or 'unknown'"),
		"runtime":         {Type: "string", Enum: []string{"all", "short", "standard", "long"}},
		"catalog":         {Type: "string", Enum: []string{"all", "unscraped", "no-cover"}},
		"sort":            {Type: "string", Enum: []string{"added", "release", "rating", "year", "code", "studio", "actor"}},
	})
}

func mcpCreateSavedViewTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"name":    strField("Unique saved view display name"),
		"filters": mcpSavedViewFiltersSchema(),
		"batchId": strField("Optional snapshot batchId"),
	}, "name", "filters")
	return core.ToolDefinition{
		Name:         MCPCreateSavedViewName,
		Description:  "Create a new saved library filter view using canonical SavedViewFiltersV1 fields with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				Name    string                       `json:"name"`
				Filters contracts.SavedViewFiltersV1 `json:"filters"`
				BatchID string                       `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Use SavedViewFiltersV1 fields: q, tag, actor, studio, mode, playState, favoriteOnly, userRating, unrated, resolution, addedWithinDays, year, runtime, catalog, sort."), nil
			}
			if args.Filters.SchemaVersion == 0 {
				args.Filters.SchemaVersion = contracts.SavedViewSchemaVersion
			}
			view, receipt, err := w.MCPCreateSavedView(ctx, mcpWriteCtx(call, args.BatchID), args.Name, args.Filters)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: map[string]any{"view": view, "snapshot": receipt}}, nil
		},
	}
}

func mcpUpdateSavedViewTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"id":      strField("Saved view id"),
		"name":    strField("Optional new display name"),
		"filters": mcpSavedViewFiltersSchema(),
		"batchId": strField("Optional snapshot batchId"),
	}, "id")
	return core.ToolDefinition{
		Name:         MCPUpdateSavedViewName,
		Description:  "Update an existing saved library filter view's name or canonical filters with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ID      string                        `json:"id"`
				Name    *string                       `json:"name"`
				Filters *contracts.SavedViewFiltersV1 `json:"filters"`
				BatchID string                        `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check SavedViewFiltersV1 field names against inputSchema."), nil
			}
			if args.Filters != nil && args.Filters.SchemaVersion == 0 {
				args.Filters.SchemaVersion = contracts.SavedViewSchemaVersion
			}
			view, receipt, err := w.MCPUpdateSavedView(ctx, mcpWriteCtx(call, args.BatchID), args.ID, args.Name, args.Filters)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: map[string]any{"view": view, "snapshot": receipt}}, nil
		},
	}
}

func mcpBookMetadataSchema() core.Schema {
	credit := object(map[string]core.Schema{
		"name":     strField("Credit name"),
		"evidence": strField("Source text supporting this credit"),
	}, "name")
	roles := core.Schema{Type: "array", Items: &credit, MaxItems: 12}
	return object(map[string]core.Schema{
		"cleanTitle":      strField("Original main title"),
		"translatedTitle": strField("Translated display title"),
		"authors":         roles,
		"circles":         roles,
		"models":          roles,
		"photographers":   roles,
		"uncertainty":     strField("Notes on unresolved credits"),
	})
}

func mcpBookPatchArgsSchema(idKey string) core.Schema {
	strList := core.Schema{Type: "array", Items: &core.Schema{Type: "string"}, MaxItems: 64}
	return object(map[string]core.Schema{
		idKey:         strField("Book id"),
		"userTitle":   strField("Optional personal display title override (empty clears)"),
		"metadata":    mcpBookMetadataSchema(),
		"favorite":    {Type: "boolean", Description: "Set favorite flag"},
		"rating":      numField("Personal rating from 0 to 5", 0, 5),
		"clearRating": {Type: "boolean", Description: "Clear personal rating"},
		"setTags":     strList,
		"addTags":     strList,
		"removeTags":  strList,
		"batchId":     strField("Optional snapshot batchId"),
	}, idKey)
}

func bookDataPatchFromArgs(raw json.RawMessage, idKey string) (id, batchID string, patch storage.MCPBookDataPatch, err error) {
	var m struct {
		ComicID     string                  `json:"comicId"`
		PhotoID     string                  `json:"photoId"`
		UserTitle   *string                 `json:"userTitle"`
		Metadata    *contracts.BookMetadata `json:"metadata"`
		Favorite    *bool                   `json:"favorite"`
		Rating      *float64                `json:"rating"`
		ClearRating bool                    `json:"clearRating"`
		SetTags     *[]string               `json:"setTags"`
		AddTags     []string                `json:"addTags"`
		RemoveTags  []string                `json:"removeTags"`
		BatchID     string                  `json:"batchId"`
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		return "", "", patch, err
	}
	id = m.ComicID
	if idKey == "photoId" {
		id = m.PhotoID
	}
	patch = storage.MCPBookDataPatch{
		UserTitle:  m.UserTitle,
		Metadata:   m.Metadata,
		Favorite:   m.Favorite,
		SetTags:    m.SetTags,
		AddTags:    m.AddTags,
		RemoveTags: m.RemoveTags,
	}
	if m.ClearRating {
		patch.RatingSet, patch.RatingClear = true, true
	} else if m.Rating != nil {
		patch.RatingSet, patch.Rating = true, *m.Rating
	}
	return id, m.BatchID, patch, nil
}

func mcpUpdateComicMetadataTool(w MCPSnapshotWriter) core.ToolDefinition {
	var avail func() bool
	if books, ok := w.(BookLibraryQuery); ok {
		avail = books.ComicLibraryEnabled
	}
	return core.ToolDefinition{
		Name:         MCPUpdateComicMetadataName,
		Description:  "Update a comic book's display title, structured metadata (authors/circles/translatedTitle), favorite, rating, and tags with automatic snapshot rollback.",
		ParamsSchema: mcpBookPatchArgsSchema("comicId"),
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackBooksLibrary,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Available:    avail,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			id, batchID, patch, err := bookDataPatchFromArgs(call.Args, "comicId")
			if err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check field types against inputSchema."), nil
			}
			var receipt storage.MCPSnapshotWriteReceipt
			if ext, ok := w.(MCPExtendedCapabilities); ok {
				receipt, err = ext.MCPUpdateComicData(ctx, mcpWriteCtx(call, batchID), id, patch)
			} else {
				receipt, err = w.MCPUpdateComicMetadata(ctx, mcpWriteCtx(call, batchID), id, patch.UserTitle, patch.Metadata)
			}
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpSetComicCommentTool(w MCPSnapshotWriter) core.ToolDefinition {
	var avail func() bool
	if books, ok := w.(BookLibraryQuery); ok {
		avail = books.ComicLibraryEnabled
	}
	schema := object(map[string]core.Schema{
		"comicId": strField("Comic book id"),
		"body":    strField("Personal note text; empty string clears the note"),
		"batchId": strField("Optional snapshot batchId"),
	}, "comicId", "body")
	return core.ToolDefinition{
		Name:         MCPSetComicCommentName,
		Description:  "Set or clear the personal note on a comic book with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackBooksLibrary,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Available:    avail,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ComicID string `json:"comicId"`
				Body    string `json:"body"`
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Pass comicId and body strings."), nil
			}
			receipt, err := w.MCPSetComicComment(ctx, mcpWriteCtx(call, args.BatchID), args.ComicID, args.Body)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpUpdatePhotoMetadataTool(w MCPSnapshotWriter) core.ToolDefinition {
	var avail func() bool
	if books, ok := w.(BookLibraryQuery); ok {
		avail = books.PhotoLibraryEnabled
	}
	return core.ToolDefinition{
		Name:         MCPUpdatePhotoMetadataName,
		Description:  "Update a photo book's display title, structured metadata (models/photographers/translatedTitle), favorite, rating, and tags with automatic snapshot rollback. Check actors_list and actors_get for model names and aliases first. Preserve original credits. Unique matches link automatically on save.",
		ParamsSchema: mcpBookPatchArgsSchema("photoId"),
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackBooksLibrary,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Available:    avail,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			id, batchID, patch, err := bookDataPatchFromArgs(call.Args, "photoId")
			if err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check field types against inputSchema."), nil
			}
			var receipt storage.MCPSnapshotWriteReceipt
			if ext, ok := w.(MCPExtendedCapabilities); ok {
				receipt, err = ext.MCPUpdatePhotoData(ctx, mcpWriteCtx(call, batchID), id, patch)
			} else {
				receipt, err = w.MCPUpdatePhotoMetadata(ctx, mcpWriteCtx(call, batchID), id, patch.UserTitle, patch.Metadata)
			}
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpSetPhotoCommentTool(w MCPSnapshotWriter) core.ToolDefinition {
	var avail func() bool
	if books, ok := w.(BookLibraryQuery); ok {
		avail = books.PhotoLibraryEnabled
	}
	schema := object(map[string]core.Schema{
		"photoId": strField("Photo book id"),
		"body":    strField("Personal note text; empty string clears the note"),
		"batchId": strField("Optional snapshot batchId"),
	}, "photoId", "body")
	return core.ToolDefinition{
		Name:         MCPSetPhotoCommentName,
		Description:  "Set or clear the personal note on a photo book with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackBooksLibrary,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Available:    avail,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				PhotoID string `json:"photoId"`
				Body    string `json:"body"`
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Pass photoId and body strings."), nil
			}
			receipt, err := w.MCPSetPhotoComment(ctx, mcpWriteCtx(call, args.BatchID), args.PhotoID, args.Body)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpUpdateActorDataTool(w MCPSnapshotWriter) core.ToolDefinition {
	strList := core.Schema{Type: "array", Items: &core.Schema{Type: "string"}, MaxItems: 64}
	schema := object(map[string]core.Schema{
		"actorId":     strField("Stable actor ID from selections_resolve or actors_list"),
		"name":        strField("Actor canonical name or alias"),
		"setTags":     strList,
		"addTags":     strList,
		"removeTags":  strList,
		"setLinks":    strList,
		"addLinks":    strList,
		"removeLinks": strList,
		"batchId":     strField("Optional snapshot batchId"),
	})
	return core.ToolDefinition{
		Name:         MCPUpdateActorDataName,
		Description:  "Supply actorId or name. Update an actor's personal user tags and/or personal external http(s) links with automatic snapshot rollback.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierSnapshotWrite,
		Annotations:  core.WriteAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ActorID     string    `json:"actorId"`
				Name        string    `json:"name"`
				SetTags     *[]string `json:"setTags"`
				AddTags     []string  `json:"addTags"`
				RemoveTags  []string  `json:"removeTags"`
				SetLinks    *[]string `json:"setLinks"`
				AddLinks    []string  `json:"addLinks"`
				RemoveLinks []string  `json:"removeLinks"`
				BatchID     string    `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check field types against inputSchema."), nil
			}
			if args.ActorID == "" && strings.TrimSpace(args.Name) == "" {
				return mcpErr(core.ErrCodeInvalidArgs, "Missing actor", "Supply actorId or name."), nil
			}
			receipt, err := w.MCPUpdateActorData(ctx, mcpWriteCtx(call, args.BatchID), storage.MCPActorDataPatch{
				ActorID:     args.ActorID,
				Name:        args.Name,
				SetTags:     args.SetTags,
				AddTags:     args.AddTags,
				RemoveTags:  args.RemoveTags,
				SetLinks:    args.SetLinks,
				AddLinks:    args.AddLinks,
				RemoveLinks: args.RemoveLinks,
			})
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}
