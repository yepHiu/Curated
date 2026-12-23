package tools

import (
	"context"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
)

// ExtendedLibraryQuery is the optional read surface for saved views, wishlist, topics, and recent tasks.
type ExtendedLibraryQuery interface {
	AgentListSavedViews(ctx context.Context) ([]contracts.SavedViewDTO, error)
	AgentSearchWishlist(ctx context.Context, status, q, cursor string, limit int) (contracts.WishlistPageDTO, error)
	AgentListTopics(ctx context.Context, limit, offset int) ([]contracts.LibraryTopicDTO, error)
	AgentListRecentTasks(ctx context.Context, limit int) []contracts.TaskDTO
}

// RegisterExtendedQueryTools registers read-only catalog tools.
func RegisterExtendedQueryTools(reg *core.Registry, query ExtendedLibraryQuery) error {
	if query == nil {
		return nil
	}
	defs := []core.ToolDefinition{
		listSavedViews(query),
		searchWishlist(query),
		listTopics(query),
		listRecentTasks(query),
	}
	for _, def := range defs {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}

func listSavedViews(q ExtendedLibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:         "views_list",
		Description:  "List the user's saved library filter views (name, id, canonical filters, sortOrder).",
		ParamsSchema: object(nil),
		Permission:   core.PermissionRead,
		Domain:       core.DomainQuery,
		Pack:         core.PackCoreCatalog,
		Tier:         core.TierRead,
		Annotations:  core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			views, err := q.AgentListSavedViews(ctx)
			if err != nil {
				return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
			}
			items := make([]map[string]any, 0, len(views))
			for _, v := range views {
				items = append(items, map[string]any{
					"id":        v.ID,
					"name":      v.Name,
					"filters":   v.Filters,
					"sortOrder": v.SortOrder,
					"updatedAt": v.UpdatedAt,
				})
			}
			return core.Result{
				OK:   true,
				Data: wrapSource(map[string]any{"total": len(items), "items": items}),
			}, nil
		},
	}
}

func searchWishlist(q ExtendedLibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:        "wishlist_search",
		Description: "Search the user's wishlist (pending, completed, in_library, or all). Paginated with cursor.",
		ParamsSchema: object(map[string]core.Schema{
			"status": {Type: "string", Description: "Filter by status (default pending)", Enum: []string{"pending", "completed", "in_library", "all"}},
			"q":      strField("Substring query over code or metadata"),
			"cursor": strField("Opaque nextCursor from a previous wishlist_search call"),
			"limit":  intField("Page size, max 50", 1, 50),
		}),
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackDiscoveryWishlist,
		Tier:        core.TierRead,
		Annotations: core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			status := strArg(args, "status")
			if status == "" {
				status = "pending"
			}
			limit := clampLimit(intArg(args, "limit", 20))
			page, err := q.AgentSearchWishlist(ctx, status, strArg(args, "q"), strArg(args, "cursor"), limit)
			if err != nil {
				return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check status and cursor values."), nil
			}
			items := make([]map[string]any, 0, len(page.Items))
			for _, item := range page.Items {
				row := map[string]any{
					"id":              item.ID,
					"code":            item.Code,
					"title":           item.Metadata.Title,
					"actors":          item.Metadata.Actors,
					"studio":          item.Metadata.Studio,
					"tags":            item.Metadata.Tags,
					"releaseDate":     item.Metadata.ReleaseDate,
					"runtimeMinutes":  item.Metadata.RuntimeMinutes,
					"status":          item.Status,
					"completed":       item.Completed,
					"enrichmentState": item.EnrichmentState,
					"movieIds":        item.MovieIDs,
					"createdAt":       item.CreatedAt,
				}
				if item.Note != "" {
					row["note"] = item.Note
				}
				items = append(items, row)
			}
			return core.Result{
				OK: true,
				Data: wrapSource(map[string]any{
					"total":        page.Total,
					"pendingCount": page.PendingCount,
					"hasMore":      page.NextCursor != "",
					"items":        items,
					"query":        map[string]any{"status": status, "q": strArg(args, "q")},
				}),
				Truncated:  page.NextCursor != "",
				NextCursor: page.NextCursor,
			}, nil
		},
	}
}

func listTopics(q ExtendedLibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:        "topics_list",
		Description: "List curated library topics/themes (id, name, description, aliases, movieCount, hidden).",
		ParamsSchema: object(map[string]core.Schema{
			"limit":  intField("Page size, max 50", 1, 50),
			"offset": intField("Page offset", 0, 100000),
		}),
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Tier:        core.TierRead,
		Annotations: core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			limit := clampLimit(intArg(args, "limit", 50))
			offset := intArg(args, "offset", 0)
			topics, err := q.AgentListTopics(ctx, limit+1, offset)
			if err != nil {
				return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
			}
			truncated := len(topics) > limit
			if truncated {
				topics = topics[:limit]
			}
			items := make([]map[string]any, 0, len(topics))
			for _, topic := range topics {
				items = append(items, map[string]any{
					"id":          topic.ID,
					"name":        topic.Name,
					"description": topic.Description,
					"movieCount":  topic.MovieCount,
					"hidden":      topic.Hidden,
				})
			}
			next := ""
			if truncated {
				next, _ = core.PageCursor(offset, limit, offset+limit+1)
			}
			return core.Result{
				OK:         true,
				Data:       wrapSource(map[string]any{"items": items, "limit": limit, "offset": offset, "hasMore": truncated}),
				Truncated:  truncated,
				NextCursor: next,
			}, nil
		},
	}
}

func listRecentTasks(q ExtendedLibraryQuery) core.ToolDefinition {
	return core.ToolDefinition{
		Name:        "tasks_list_recent",
		Description: "List recent finished background tasks (bounded to 25). Comic and photo tasks appear only when their Beta is enabled.",
		ParamsSchema: object(map[string]core.Schema{
			"limit": intField("Max rows, default 10, max 25", 1, 25),
		}),
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackOpsControl,
		Tier:        core.TierRead,
		Annotations: core.ReadAnnotations(),
		Handler: func(ctx context.Context, call core.Call) (core.Result, error) {
			args := decodeArgs(call.Args)
			limit := intArg(args, "limit", 10)
			if limit <= 0 {
				limit = 10
			}
			if limit > 25 {
				limit = 25
			}
			raw := q.AgentListRecentTasks(ctx, limit)
			libQuery, _ := q.(LibraryQuery)
			items := make([]map[string]any, 0, len(raw))
			for _, task := range raw {
				if libQuery != nil && !isAgentVisibleTask(libQuery, task.Type) {
					continue
				} else if libQuery == nil && !isMovieTask(task.Type) {
					continue
				}
				items = append(items, map[string]any{
					"taskId":     task.TaskID,
					"type":       task.Type,
					"status":     task.Status,
					"progress":   task.Progress,
					"message":    task.Message,
					"finishedAt": task.FinishedAt,
				})
			}
			return core.Result{
				OK:   true,
				Data: wrapSource(map[string]any{"items": items}),
			}, nil
		},
	}
}
