package tools

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/storage"
)

// RegisterCurationTools exposes bounded read-only queries over the shared library.
func RegisterCurationTools(reg *core.Registry, store *storage.SQLiteStore) error {
	if store == nil {
		return nil
	}
	for _, def := range []core.ToolDefinition{runSavedView(store), topicOrganizationStatus(store), listResumeCandidates(store), listMetadataGaps(store), previewMovieTopicChanges(store)} {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}

// curationPageSchema adds the shared offset pagination arguments to a query.
func curationPageSchema(props map[string]core.Schema, required ...string) core.Schema {
	props["limit"] = intField("Page size (default 20)", 1, 50)
	props["offset"] = intField("Rows to skip", 0, 1000000)
	return object(props, required...)
}

// curationPage returns pagination metadata alongside the privacy-projected result.
func curationPage(data map[string]any, offset, limit, total int) core.Result {
	data["limit"] = limit
	data["offset"] = offset
	next, more := core.PageCursor(offset, limit, total)
	return core.Result{OK: true, Data: wrapSource(data), NextCursor: next, Truncated: more}
}

// curationReadError omits database and filesystem details from external tool errors.
func curationReadError(err error) core.Result {
	if errors.Is(err, storage.ErrSavedViewNotFound) {
		return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: "Saved view not found. Use list_saved_views to find its ID."}}
	}
	return core.Result{Error: &core.ToolError{Code: "AI_CHAT_FAILED", Message: "Library query failed."}}
}

// runSavedView returns the page of movie cards selected by a persisted view.
func runSavedView(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "run_saved_view",
		Description:  "Execute a saved library view by ID using its filters and ordering. Returns paginated movies.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		ParamsSchema: curationPageSchema(map[string]core.Schema{"viewId": strField("ID from list_saved_views")}, "viewId"),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			// Resolve the saved definition at call time so edits take effect immediately.
			args := decodeArgs(call.Args)
			limit, offset := intArg(args, "limit", 20), intArg(args, "offset", 0)
			page, err := store.RunSavedView(ctx, strArg(args, "viewId"), limit, offset)
			if err != nil {
				return curationReadError(err), nil
			}
			items := make([]map[string]any, 0, len(page.Items))
			for _, movie := range page.Items {
				items = append(items, movieCard(movie))
			}
			return curationPage(map[string]any{"total": page.Total, "items": items}, offset, limit, page.Total), nil
		},
	}
}

var issueReasonCode = regexp.MustCompile(`^(?:VOCABULARY_)?(?:AI_[A-Z0-9_]{1,64}|SOURCE_TOO_LONG|MOVIE_UNAVAILABLE|TAG_WRITE_REJECTED|USER_TAGS_CHANGED)$`)

// topicOrganizationStatus returns current coverage and optionally one page of issue codes.
func topicOrganizationStatus(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "get_topic_organization_status",
		Description:  "Count organized, outdated, unorganized and failed movies. Set includeIssues to page through failures.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		ParamsSchema: curationPageSchema(map[string]core.Schema{"includeIssues": {Type: "boolean", Description: "Include failed items and their reason codes (default false)"}}),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			// Avoid copying source text or arbitrary legacy error messages into MCP results.
			args := decodeArgs(call.Args)
			stats, err := store.TagOrganizationStats(ctx)
			if err != nil {
				return curationReadError(err), nil
			}
			data := map[string]any{"stats": stats}
			if args["includeIssues"] != true {
				return core.Result{OK: true, Data: wrapSource(data)}, nil
			}
			limit, offset := intArg(args, "limit", 20), intArg(args, "offset", 0)
			issues, err := store.TagOrganizationIssues(ctx, limit, offset)
			if err != nil {
				return curationReadError(err), nil
			}
			items := make([]map[string]any, 0, len(issues))
			for _, issue := range issues {
				reason := issue.Reason
				if !issueReasonCode.MatchString(reason) {
					reason = "REVIEW_REQUIRED"
				}
				items = append(items, map[string]any{"movieId": issue.MovieID, "title": issue.Title, "reason": reason})
			}
			data["items"] = items
			return curationPage(data, offset, limit, stats.NeedsAttention), nil
		},
	}
}

// listResumeCandidates offers recent unfinished parts which fit the user's time budget.
func listResumeCandidates(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "list_resume_candidates",
		Description:  "List recently played unfinished movie parts. Remaining time is per file. Unknown durations have remainingSec=null and are excluded when a time budget is supplied.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		ParamsSchema: curationPageSchema(map[string]core.Schema{"maxRemainingMinutes": intField("Only parts with this many minutes or less remaining", 1, 10080)}),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			// Fetch one extra row to detect another page without counting all progress.
			args := decodeArgs(call.Args)
			limit, offset := intArg(args, "limit", 20), intArg(args, "offset", 0)
			items, err := store.ListResumeCandidates(ctx, intArg(args, "maxRemainingMinutes", 0), limit+1, offset)
			if err != nil {
				return curationReadError(err), nil
			}
			end := offset + len(items)
			return curationPage(map[string]any{"items": items[:min(len(items), limit)]}, offset, limit, end), nil
		},
	}
}

// listMetadataGaps locates missing catalog fields without a filesystem health scan.
func listMetadataGaps(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "list_metadata_gaps",
		Description:  "Find active movies missing a cover (no cover URL or registered local poster) or an effective summary (empty or pending scrape). Returns total and missing fields.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		ParamsSchema: curationPageSchema(map[string]core.Schema{"field": {Type: "string", Enum: []string{"all", "cover", "summary"}, Description: "Field to filter on (default all)"}}),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			// Return all missing fields on each match, even when filtering for one field.
			args := decodeArgs(call.Args)
			limit, offset := intArg(args, "limit", 20), intArg(args, "offset", 0)
			items, total, err := store.ListMetadataGaps(ctx, strArg(args, "field"), limit, offset)
			if err != nil {
				return curationReadError(err), nil
			}
			return curationPage(map[string]any{"items": items, "total": total}, offset, limit, total), nil
		},
	}
}

// previewMovieTopicChanges previews membership edits without registering topics or issuing write tokens.
func previewMovieTopicChanges(store *storage.SQLiteStore) core.ToolDefinition {
	names := core.Schema{Type: "array", MaxItems: 32, Items: &core.Schema{Type: "string", MinLength: 1, MaxLength: 64}}
	return core.ToolDefinition{
		Name:         "preview_movie_topic_changes",
		Description:  "Preview movie user-tag membership for up to 50 explicit movie IDs. Supply setTopics, addTopics and/or removeTopics, applied in that order, just like mcp_update_movie_topics. An explicit empty set clears membership. Returns counts and IDs; never writes.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		ParamsSchema: object(map[string]core.Schema{"movieIds": {Type: "array", MinItems: 1, MaxItems: 50, Items: &core.Schema{Type: "string", MinLength: 1, MaxLength: 200}}, "setTopics": names, "addTopics": names, "removeTopics": names}, "movieIds"),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			// Typed decoding preserves the distinction between an omitted set and an explicit empty set.
			var args struct {
				MovieIDs                []string
				SetTopics               *[]string
				AddTopics, RemoveTopics []string
			}
			if err := json.Unmarshal(call.Args, &args); err != nil || args.SetTopics == nil && len(args.AddTopics)+len(args.RemoveTopics) == 0 {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: "Supply movieIds and at least one topic operation."}}, nil
			}
			for _, id := range args.MovieIDs {
				if strings.TrimSpace(id) == "" {
					return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: "Movie IDs must be nonempty."}}, nil
				}
			}
			preview, err := store.PreviewMovieTopicChanges(ctx, args.MovieIDs, args.SetTopics, args.AddTopics, args.RemoveTopics)
			if errors.Is(err, storage.ErrInvalidUserTags) {
				return core.Result{Error: &core.ToolError{Code: "AI_TOOL_INVALID_ARGS", Message: err.Error()}}, nil
			}
			if err != nil {
				return curationReadError(err), nil
			}
			return core.Result{OK: true, Data: wrapSource(map[string]any{
				"wouldChangeCount": len(preview.Changed), "wouldChangeIds": preview.Changed,
				"unchangedCount": len(preview.Unchanged), "unchangedIds": preview.Unchanged,
				"missingCount": len(preview.Missing), "missingIds": preview.Missing,
			})}, nil
		},
	}
}
