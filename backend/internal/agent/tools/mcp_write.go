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
	MCPBeginChangeBatchName     = "mcp_begin_change_batch"
	MCPEndChangeBatchName       = "mcp_end_change_batch"
	MCPUpdateMovieUserDataName  = "mcp_update_movie_user_data"
	MCPSetMovieCommentName      = "mcp_set_movie_comment"
	MCPUpsertTopicName          = "mcp_upsert_topic"
	MCPUpdateMovieTopicsName    = "mcp_update_movie_topics"
	MCPCreateSavedViewName      = "mcp_create_saved_view"
	MCPUpdateSavedViewName      = "mcp_update_saved_view"
	MCPUpdateComicMetadataName  = "mcp_update_comic_metadata"
	MCPSetComicCommentName      = "mcp_set_comic_comment"
	MCPUpdatePhotoMetadataName  = "mcp_update_photo_metadata"
	MCPSetPhotoCommentName      = "mcp_set_photo_comment"
	MCPUpdateActorDataName      = "mcp_update_actor_data"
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
		return core.Result{Error: &core.ToolError{Code: "COMMON_NOT_FOUND", Message: err.Error()}}
	case errors.Is(err, storage.ErrMCPSnapshotBatchLimit):
		return core.Result{Error: &core.ToolError{Code: "AI_RATE_LIMITED", Message: err.Error()}}
	case errors.Is(err, storage.ErrMovieNotFound), errors.Is(err, storage.ErrMovieNotFoundForPatch),
		errors.Is(err, storage.ErrComicBookNotFound), errors.Is(err, storage.ErrPhotoBookNotFound),
		errors.Is(err, storage.ErrSavedViewNotFound), errors.Is(err, storage.ErrMCPSnapshotTopicNotFound),
		errors.Is(err, contracts.ErrActorNotFound):
		return core.Result{Error: &core.ToolError{Code: "COMMON_NOT_FOUND", Message: err.Error()}}
	case errors.Is(err, ErrComicLibraryDisabled):
		return core.Result{Error: &core.ToolError{Code: contracts.ErrorCodeComicLibraryDisabled, Message: err.Error()}}
	case errors.Is(err, ErrPhotoLibraryDisabled):
		return core.Result{Error: &core.ToolError{Code: contracts.ErrorCodePhotoLibraryDisabled, Message: err.Error()}}
	case errors.Is(err, storage.ErrInvalidUserRating), errors.Is(err, storage.ErrInvalidUserTags),
		errors.Is(err, storage.ErrMovieCommentTooLong), errors.Is(err, storage.ErrBookCommentTooLong),
		errors.Is(err, storage.ErrSavedViewNameConflict), errors.Is(err, storage.ErrSavedViewLimit),
		errors.Is(err, storage.ErrMCPSnapshotTopicConflict):
		return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}
	default:
		return core.Result{Error: &core.ToolError{Code: "AI_CHAT_FAILED", Message: err.Error()}}
	}
}

func mcpBeginChangeBatchTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"title": strField("Short descriptive title for this batch of changes (shown in Curated snapshot rollback UI)"),
	}, "title")
	return core.ToolDefinition{
		Name:         MCPBeginChangeBatchName,
		Description:  "Start a named snapshot change batch so subsequent MCP writes are grouped together for one-click diff and rollback in Curated.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				Title string `json:"title"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
		"batchId":                 strField("Optional snapshot batchId from mcp_begin_change_batch"),
		"favorite":                {Type: "boolean", Description: "Set favorite flag"},
		"userRating":              {Type: "number", Description: "Personal rating from 0 to 5"},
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
		Description:  "Update user-owned fields on one movie (favorite, personal rating, display title/summary/studio/releaseDate/runtime overrides, and user tags). Automatically records a reversible row-level snapshot; never modifies scraped NFO fields or media files.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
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
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				MovieID string `json:"movieId"`
				Body    string `json:"body"`
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
			}
			if strings.TrimSpace(args.ID) == "" && strings.TrimSpace(args.Name) == "" {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: "id or name is required"}}, nil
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
		"movieId":             strField("Local movie id"),
		"addTopics":           strList,
		"removeTopics":        strList,
		"setTopics":           strList,
		"createMissingTopics": {Type: "boolean", Description: "When true, automatically register missing topic names in library_topics before tagging"},
		"batchId":             strField("Optional snapshot batchId"),
	}, "movieId")
	return core.ToolDefinition{
		Name:         MCPUpdateMovieTopicsName,
		Description:  "Assign, remove, or replace topic/user tags on a movie with automatic snapshot rollback. Optionally registers missing topics in library_topics.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				MovieID             string    `json:"movieId"`
				AddTopics           []string  `json:"addTopics"`
				RemoveTopics        []string  `json:"removeTopics"`
				SetTopics           *[]string `json:"setTopics"`
				CreateMissingTopics bool      `json:"createMissingTopics"`
				BatchID             string    `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
			receipt, err := w.MCPUpdateMovieUserData(ctx, wctx, storage.MCPMovieUserDataPatch{
				MovieID:        args.MovieID,
				SetUserTags:    args.SetTopics,
				AddUserTags:    args.AddTopics,
				RemoveUserTags: args.RemoveTopics,
			})
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: map[string]any{"snapshot": receipt, "createdTopics": createdTopics}}, nil
		},
	}
}

func mcpSavedViewFiltersSchema() core.Schema {
	strArr := core.Schema{Type: "array", Items: &core.Schema{Type: "string"}}
	return object(map[string]core.Schema{
		"schemaVersion": {Type: "integer", Description: "Always 1"},
		"query":         strField("Optional search query"),
		"actors":        strArr,
		"studios":       strArr,
		"tags":          strArr,
		"playState":     {Type: "string", Enum: []string{"all", "unplayed", "playing", "played"}},
		"runtime":       {Type: "string", Enum: []string{"all", "short", "medium", "long"}},
		"favoriteOnly":  {Type: "boolean"},
		"minRating":     {Type: "number"},
		"sortBy":        strField("Optional sort field"),
		"sortOrder":     {Type: "string", Enum: []string{"asc", "desc"}},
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
		Description:  "Create a new saved library filter view with automatic snapshot rollback support (reverting removes the created view).",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				Name    string                     `json:"name"`
				Filters contracts.SavedViewFiltersV1 `json:"filters"`
				BatchID string                     `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
		Description:  "Update an existing saved library filter view's name or filters with automatic snapshot rollback support.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ID      string                      `json:"id"`
				Name    *string                     `json:"name"`
				Filters *contracts.SavedViewFiltersV1 `json:"filters"`
				BatchID string                      `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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

func mcpUpdateComicMetadataTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"comicId":   strField("Comic book id"),
		"userTitle": strField("Optional personal display title override (empty clears)"),
		"metadata":  mcpBookMetadataSchema(),
		"batchId":   strField("Optional snapshot batchId"),
	}, "comicId")
	return core.ToolDefinition{
		Name:         MCPUpdateComicMetadataName,
		Description:  "Update a comic book's display title override and/or structured metadata (authors, circles, translated title) with automatic snapshot rollback. Requires a configured comic directory.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ComicID   string                  `json:"comicId"`
				UserTitle *string                 `json:"userTitle"`
				Metadata  *contracts.BookMetadata `json:"metadata"`
				BatchID   string                  `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
			}
			receipt, err := w.MCPUpdateComicMetadata(ctx, mcpWriteCtx(call, args.BatchID), args.ComicID, args.UserTitle, args.Metadata)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpSetComicCommentTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"comicId": strField("Comic book id"),
		"body":    strField("Personal note text; empty string clears the note"),
		"batchId": strField("Optional snapshot batchId"),
	}, "comicId", "body")
	return core.ToolDefinition{
		Name:         MCPSetComicCommentName,
		Description:  "Set or clear the personal note on a comic book with automatic snapshot rollback. Requires a configured comic directory.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				ComicID string `json:"comicId"`
				Body    string `json:"body"`
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
	schema := object(map[string]core.Schema{
		"photoId":   strField("Photo book id"),
		"userTitle": strField("Optional personal display title override (empty clears)"),
		"metadata":  mcpBookMetadataSchema(),
		"batchId":   strField("Optional snapshot batchId"),
	}, "photoId")
	return core.ToolDefinition{
		Name:         MCPUpdatePhotoMetadataName,
		Description:  "Update a photo book's display title override and/or structured metadata (models, photographers, translated title) with automatic snapshot rollback. Requires a configured photo directory.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				PhotoID   string                  `json:"photoId"`
				UserTitle *string                 `json:"userTitle"`
				Metadata  *contracts.BookMetadata `json:"metadata"`
				BatchID   string                  `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
			}
			receipt, err := w.MCPUpdatePhotoMetadata(ctx, mcpWriteCtx(call, args.BatchID), args.PhotoID, args.UserTitle, args.Metadata)
			if err != nil {
				return mapMCPWriteErr(err), nil
			}
			return core.Result{OK: true, Data: receipt}, nil
		},
	}
}

func mcpSetPhotoCommentTool(w MCPSnapshotWriter) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"photoId": strField("Photo book id"),
		"body":    strField("Personal note text; empty string clears the note"),
		"batchId": strField("Optional snapshot batchId"),
	}, "photoId", "body")
	return core.ToolDefinition{
		Name:         MCPSetPhotoCommentName,
		Description:  "Set or clear the personal note on a photo book with automatic snapshot rollback. Requires a configured photo directory.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				PhotoID string `json:"photoId"`
				Body    string `json:"body"`
				BatchID string `json:"batchId"`
			}
			if err := json.Unmarshal(call.Args, &args); err != nil {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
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
		"name":        strField("Actor canonical name or alias"),
		"setTags":     strList,
		"addTags":     strList,
		"removeTags":  strList,
		"setLinks":    strList,
		"addLinks":    strList,
		"removeLinks": strList,
		"batchId":     strField("Optional snapshot batchId"),
	}, "name")
	return core.ToolDefinition{
		Name:         MCPUpdateActorDataName,
		Description:  "Update an actor's personal user tags and/or personal external http(s) links with automatic snapshot rollback. Never alters scraped homepage or profile fields.",
		ParamsSchema: schema,
		Permission:   core.PermissionSnapshotWrite,
		Domain:       core.DomainMCPWrite,
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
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
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
			}
			receipt, err := w.MCPUpdateActorData(ctx, mcpWriteCtx(call, args.BatchID), storage.MCPActorDataPatch{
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
