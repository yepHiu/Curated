package tools

import (
	"context"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
)

func listActors(q LibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:        "actors_list",
		Description: "List actors that appear in the library. q matches actor name or actor user tags. actorTag is an exact actor user tag. sort is name or movieCount.",
		ParamsSchema: object(map[string]core.Schema{
			"q":        strField("Substring match on actor name or actor user tags"),
			"actorTag": strField("Exact actor user tag"),
			"sort":     {Type: "string", Enum: []string{"name", "movieCount"}},
			"limit":    intField("Page size, max 50", 1, 50),
			"offset":   intField("Page offset", 0, 100000),
		}),
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Tier:        core.TierRead,
		Annotations: core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			limit := clampLimit(intArg(args, "limit", 20))
			offset := intArg(args, "offset", 0)
			page, err := q.ListActors(ctx, contracts.ListActorsRequest{
				Q:        strArg(args, "q"),
				ActorTag: strArg(args, "actorTag"),
				Sort:     strArg(args, "sort"),
				Limit:    limit,
				Offset:   offset,
			})
			if err != nil {
				return mcpErr(core.ErrCodeInternal, err.Error(), "Retry with valid actor filters."), nil
			}
			items := make([]map[string]any, 0, len(page.Actors))
			for _, actor := range page.Actors {
				items = append(items, map[string]any{
					"actorId":    actor.ActorID,
					"name":       actor.Name,
					"movieCount": actor.MovieCount,
					"userTags":   actor.UserTags,
				})
			}
			next, truncated := core.PageCursor(offset, limit, page.Total)
			return core.Result{
				OK:         true,
				Data:       wrapSource(map[string]any{"total": page.Total, "hasMore": truncated, "items": items, "query": map[string]any{"q": strArg(args, "q"), "actorTag": strArg(args, "actorTag"), "sort": strArg(args, "sort")}}),
				Truncated:  truncated,
				NextCursor: next,
			}, nil
		},
	}
}

func getActorProfile(q LibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:        "actors_get",
		Description: "Get one actor profile by actorId, display name or alias. Includes summary, scraped homepage, aliases, user tags, and user external links.",
		ParamsSchema: object(map[string]core.Schema{
			"actorId": strField("Stable actor ID"),
			"name":    strField("Actor display name or alias"),
		}),
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Tier:        core.TierRead,
		Annotations: core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			id, name := strArg(args, "actorId"), strArg(args, "name")
			var profile contracts.ActorProfileDTO
			var err error
			if name != "" {
				profile, err = q.GetActorProfile(ctx, name)
			} else if byID, ok := q.(interface {
				GetActorProfileByID(context.Context, string) (contracts.ActorProfileDTO, error)
			}); ok && id != "" {
				profile, err = byID.GetActorProfileByID(ctx, id)
			} else {
				return mcpErr(core.ErrCodeInvalidArgs, "Missing actor", "Supply actorId or name."), nil
			}
			if id != "" && profile.ActorID != id {
				return mcpErr(core.ErrCodeNotFound, "Actor not found or mismatched", "Recheck the actor ID."), nil
			}
			if err != nil {
				return mcpErr(core.ErrCodeNotFound, "actor not found", "Use actors_list or entities_resolve to confirm the canonical actor name."), nil
			}
			payload := map[string]any{
				"actorId":        profile.ActorID,
				"name":           profile.Name,
				"summary":        profile.Summary,
				"aliases":        profile.Aliases,
				"userTags":       profile.UserTags,
				"externalLinks":  profile.ExternalLinks,
				"hasLocalAvatar": profile.HasLocalAvatar,
			}
			if homepage := strings.TrimSpace(profile.Homepage); homepage != "" {
				payload["homepage"] = homepage
			}
			return core.Result{OK: true, Data: wrapSource(payload)}, nil
		},
	}
}
