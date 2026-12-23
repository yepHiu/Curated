package tools

import (
	"context"
	"encoding/json"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
)

func decodeArgs(raw json.RawMessage) map[string]any {
	var args map[string]any
	_ = json.Unmarshal(raw, &args)
	if args == nil {
		args = map[string]any{}
	}
	return args
}

func searchMovies(q LibraryQuery) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"q":          strField("Free-text query over title, code, actors, studio, summary"),
		"tag":        strField("Comma-separated exact tags (metadata or user); all must match (AND)"),
		"excludeTag": strField("Comma-separated exact tags to exclude"),
		"actor":      strField("Comma-separated exact actor names or aliases; all must appear (AND)"),
		"studio":     strField("Comma-separated studios; any may match (OR)"),
		"topicId":    strField("Exact canonical topic/user-tag ID"),
		"playState":  {Type: "string", Description: "Filter by playback status", Enum: []string{"unwatched", "in-progress", "completed", "unplayed", "playing", "played"}},
		"userRating": numField("Minimum local user rating (0-5)", 0, 5),
		"maxRating":  numField("Maximum local user rating (0-5)", 0, 5),
		"unrated":    {Type: "boolean", Description: "Only movies without a local user rating"},
		"resolution": strField("Normalized resolution such as 4k, 1080p, 720p, 480p"),
		"year":       strField("Exact 4-digit year or 'unknown'"),
		"runtime":    {Type: "string", Description: "Duration bucket: short (<90m), standard (90-150m), long (>150m)", Enum: []string{"short", "standard", "long"}},
		"catalog":    {Type: "string", Description: "Catalog completeness filter", Enum: []string{"unscraped", "no-cover"}},
		"addedAfter": strField("ISO date; movies added on or after this day"),
		"mode":       {Type: "string", Description: "Browse mode: all, library, fc2, favorites, recent, or trash", Enum: []string{"all", "library", "fc2", "favorites", "recent", "trash"}},
		"sort":       {Type: "string", Description: "Sort order", Enum: []string{"added", "release", "rating", "year", "code", "studio", "actor", "runtime", "title"}},
		"limit":      intField("Page size, max 50", 1, 50),
		"offset":     intField("Page offset", 0, 100000),
	})
	return core.ToolDefinition{
		Name: "movies_search",
		Description: "Search and sort the local movie library with full canonical filters (including mode=fc2, year, runtime, unrated, topicId, excludeTag, rating range, playState, and sort). " +
			"Multiple tag/actor values are AND; multiple studio values are OR. Always paginate with limit (max 50) and offset.",
		ParamsSchema: schema,
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCatalog,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			limit := clampLimit(intArg(args, "limit", 20))
			offset := intArg(args, "offset", 0)
			mode := strArg(args, "mode")
			if mode == "all" {
				mode = ""
			}
			var excludeTags []string
			if excl := strArg(args, "excludeTag"); excl != "" {
				for _, part := range strings.Split(excl, ",") {
					if trimmed := strings.TrimSpace(part); trimmed != "" {
						excludeTags = append(excludeTags, trimmed)
					}
				}
			}
			unrated := false
			if b := boolPtrArg(args, "unrated"); b != nil {
				unrated = *b
			}
			page, err := q.ListMovies(ctx, contracts.ListMoviesRequest{
				Query:         strArg(args, "q"),
				Tag:           strArg(args, "tag"),
				ExcludeTags:   excludeTags,
				Actor:         strArg(args, "actor"),
				Studio:        strArg(args, "studio"),
				TopicID:       strArg(args, "topicId"),
				PlayState:     strArg(args, "playState"),
				UserRating:    floatPtrArg(args, "userRating"),
				MaxUserRating: floatPtrArg(args, "maxRating"),
				Unrated:       unrated,
				Resolution:    strArg(args, "resolution"),
				Year:          strArg(args, "year"),
				Runtime:       strArg(args, "runtime"),
				Catalog:       strArg(args, "catalog"),
				AddedAfter:    strArg(args, "addedAfter"),
				Mode:          mode,
				Sort:          strArg(args, "sort"),
				Limit:         limit,
				Offset:        offset,
			})
			if err != nil {
				return mcpErr(core.ErrCodeInternal, err.Error(), "Verify filter values and retry."), nil
			}
			cards := make([]map[string]any, 0, len(page.Items))
			for _, item := range page.Items {
				cards = append(cards, movieCard(item))
			}
			next, truncated := core.PageCursor(offset, limit, page.Total)
			return core.Result{
				OK: true,
				Data: wrapSource(map[string]any{
					"total": page.Total, "items": cards, "limit": limit, "offset": offset, "hasMore": truncated,
					"query": map[string]any{"q": strArg(args, "q"), "tag": strArg(args, "tag"), "actor": strArg(args, "actor"), "studio": strArg(args, "studio"), "playState": strArg(args, "playState"), "mode": mode, "sort": strArg(args, "sort")},
				}),
				Truncated:  truncated,
				NextCursor: next,
			}, nil
		},
	}
}

func getMovieDetail(q LibraryQuery) core.ToolDefinition {
	schema := object(map[string]core.Schema{
		"movieId": strField("Stable movie id"),
		"include": {Type: "array", Description: "Optional extra sections", Items: &core.Schema{Type: "string", Enum: []string{"comment", "progress", "files", "provenance", "subtitles", "frames"}}},
	}, "movieId")
	return core.ToolDefinition{
		Name:         "movies_get",
		Description:  "Get full metadata for one movie by id. Optional include: comment, progress, files (part IDs/status/duration/resolution without disk paths), provenance (field source/protection), subtitles, frames.",
		ParamsSchema: schema,
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCatalog,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			id := strArg(args, "movieId")
			detail, err := q.GetMovieDetail(ctx, id)
			if err != nil {
				return mcpErr(core.ErrCodeNotFound, "movie not found", "Use entities_resolve or movies_search to find a valid movieId."), nil
			}
			payload := movieDetailCard(detail)
			capQuery, _ := q.(MCPExtendedCapabilities)
			for _, inc := range includeArgs(args["include"]) {
				switch inc {
				case "comment":
					comment, _ := q.GetMovieComment(ctx, id)
					payload["comment"] = comment.Body
				case "progress":
					pos, dur, updated, ok, _ := q.GetPlaybackProgress(ctx, id)
					if ok {
						payload["progress"] = map[string]any{"positionSec": pos, "durationSec": dur, "updatedAt": updated}
					} else {
						payload["progress"] = nil
					}
				case "files":
					files := make([]map[string]any, 0, len(detail.Files))
					for _, f := range detail.Files {
						files = append(files, map[string]any{
							"id":          f.ID,
							"partIndex":   f.PartIndex,
							"status":      f.Status,
							"durationSec": f.DurationSec,
							"resolution":  f.Resolution,
						})
					}
					payload["files"] = files
				case "provenance":
					payload["fieldProvenance"] = detail.FieldProvenance
				case "subtitles":
					if capQuery != nil {
						subs, _ := capQuery.MCPListMovieSubtitles(ctx, id, "")
						payload["subtitles"] = subs
					}
				case "frames":
					if frames, ferr := q.QueryCuratedFrames(ctx, "", "", id, "", 20, 0); ferr == nil {
						payload["frames"] = frames.Items
						payload["frameTotal"] = frames.Total
					}
				}
			}
			return core.Result{OK: true, Data: wrapSource(payload)}, nil
		},
	}
}

func getLibraryOverview(q LibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "library_overview",
		Description:  "Library capacity overview: movie counts, storage path status (paths redacted), curated frames, and enabled comic/photo counts. Use this first to orient before searching.",
		ParamsSchema: object(nil),
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCatalog,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			data, err := q.AgentLibraryOverview(ctx)
			if err != nil {
				return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
			}
			return core.Result{OK: true, Data: wrapSource(data)}, nil
		},
	}
}

func movieCard(item contracts.MovieListItemDTO) map[string]any {
	actors := item.Actors
	if len(actors) > 5 {
		actors = actors[:5]
	}
	card := map[string]any{
		"id":             item.ID,
		"code":           item.Code,
		"title":          item.Title,
		"year":           item.Year,
		"studio":         item.Studio,
		"actors":         actors,
		"userRating":     item.UserRating,
		"rating":         item.Rating,
		"isFavorite":     item.IsFavorite,
		"runtimeMinutes": item.RuntimeMinutes,
		"resolution":     item.Resolution,
		"addedAt":        item.AddedAt,
		"releaseDate":    item.ReleaseDate,
		"coverUrl":       item.CoverURL,
		"thumbUrl":       item.ThumbURL,
	}
	if item.FileCount > 0 {
		card["fileCount"] = item.FileCount
	}
	return card
}

func movieDetailCard(detail contracts.MovieDetailDTO) map[string]any {
	card := movieCard(detail.MovieListItemDTO)
	card["summary"] = detail.Summary
	card["tags"] = detail.Tags
	card["userTags"] = detail.UserTags
	card["releaseDate"] = detail.ReleaseDate
	if strings.TrimSpace(detail.Director) != "" {
		card["director"] = strings.TrimSpace(detail.Director)
	}
	if detail.UserCover != nil {
		card["userCover"] = detail.UserCover
	}
	if homepage := strings.TrimSpace(detail.Homepage); homepage != "" {
		card["homepage"] = homepage
	}
	if strings.TrimSpace(detail.MetadataProvider) != "" {
		card["metadataProvider"] = strings.TrimSpace(detail.MetadataProvider)
	}
	if detail.MetadataRating != 0 {
		card["metadataRating"] = detail.MetadataRating
	}
	if len(detail.PreviewImages) > 0 {
		card["previewCount"] = len(detail.PreviewImages)
	}
	return card
}

func includeArgs(raw any) []string {
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, _ := item.(string)
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func mcpErr(code, message, hint string) core.Result {
	return core.Result{
		OK: false,
		Error: &core.ToolError{
			Code:    code,
			Message: message,
			Hint:    hint,
		},
	}
}
