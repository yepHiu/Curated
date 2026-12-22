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

func curationPageSchema(props map[string]core.Schema, required ...string) core.Schema {
	props["limit"] = intField("Page size (default 20)", 1, 50)
	props["offset"] = intField("Rows to skip", 0, 1000000)
	return object(props, required...)
}

func curationPage(data map[string]any, offset, limit, total int) core.Result {
	data["limit"] = limit
	data["offset"] = offset
	next, more := core.PageCursor(offset, limit, total)
	data["hasMore"] = more
	return core.Result{OK: true, Data: wrapSource(data), NextCursor: next, Truncated: more}
}

func curationReadError(err error) core.Result {
	if errors.Is(err, storage.ErrSavedViewNotFound) {
		return mcpErr(core.ErrCodeNotFound, "Saved view not found.", "Use views_list to find a valid viewId.")
	}
	return mcpErr(core.ErrCodeInternal, "Library query failed.", "Verify parameters and retry.")
}

func runSavedView(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "views_run",
		Description:  "Execute a saved library view by ID using its full canonical filters and ordering. Returns paginated movies.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCatalog,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		ParamsSchema: curationPageSchema(map[string]core.Schema{"viewId": strField("ID from views_list")}, "viewId"),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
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

func topicOrganizationStatus(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "curation_org_status",
		Description:  "Count organized, outdated, unorganized and failed movies. Set includeIssues to page through failure reason codes.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		ParamsSchema: curationPageSchema(map[string]core.Schema{"includeIssues": {Type: "boolean", Description: "Include failed items and their reason codes (default false)"}}),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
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

func listResumeCandidates(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "resume_candidates",
		Description:  "List recently played unfinished movie parts. Remaining time is per file. Unknown durations have remainingSec=null and are excluded when maxRemainingMinutes is supplied.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		ParamsSchema: curationPageSchema(map[string]core.Schema{"maxRemainingMinutes": intField("Only parts with this many minutes or less remaining", 1, 10080)}),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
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

func listMetadataGaps(store *storage.SQLiteStore) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "curation_metadata_gaps",
		Description:  "Find active movies missing catalog fields without a filesystem scan. field supports all (cover/summary), any (all tracked gaps), cover, summary, actors, tags, director, or rating.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		ParamsSchema: curationPageSchema(map[string]core.Schema{"field": {Type: "string", Enum: []string{"all", "any", "cover", "summary", "actors", "tags", "director", "rating"}, Description: "Field to filter on (default all)"}}),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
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

func previewMovieTopicChanges(store *storage.SQLiteStore) core.ToolDefinition {
	names := core.Schema{Type: "array", MaxItems: 32, Items: &core.Schema{Type: "string", MinLength: 1, MaxLength: 64}}
	return core.ToolDefinition{
		Name:         "movies_preview_topics",
		Description:  "Dry-run preview of movie user-tag membership for up to 50 explicit movie IDs. Never writes. Equivalent to calling movies_batch_set_topics with dryRun=true.",
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCuration,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		ParamsSchema: object(map[string]core.Schema{"movieIds": {Type: "array", MinItems: 1, MaxItems: 50, Items: &core.Schema{Type: "string", MinLength: 1, MaxLength: 200}}, "setTopics": names, "addTopics": names, "removeTopics": names}, "movieIds"),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			var args struct {
				MovieIDs                []string
				SetTopics               *[]string
				AddTopics, RemoveTopics []string
			}
			if err := json.Unmarshal(call.Args, &args); err != nil || args.SetTopics == nil && len(args.AddTopics)+len(args.RemoveTopics) == 0 {
				return mcpErr(core.ErrCodeInvalidArgs, "Supply movieIds and at least one topic operation.", "Provide setTopics, addTopics, or removeTopics."), nil
			}
			for _, id := range args.MovieIDs {
				if strings.TrimSpace(id) == "" {
					return mcpErr(core.ErrCodeInvalidArgs, "Movie IDs must be nonempty.", "Remove blank entries from movieIds."), nil
				}
			}
			preview, err := store.PreviewMovieTopicChanges(ctx, args.MovieIDs, args.SetTopics, args.AddTopics, args.RemoveTopics)
			if errors.Is(err, storage.ErrInvalidUserTags) {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Keep topic names non-empty and within length limits."), nil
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
