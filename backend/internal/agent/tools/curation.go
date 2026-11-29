package tools

import (
	"context"
	"errors"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/storage"
)

// RegisterCurationTools exposes bounded read-only queries over the shared library.
func RegisterCurationTools(reg *core.Registry, store *storage.SQLiteStore) error {
	if store == nil {
		return nil
	}
	for _, def := range []core.ToolDefinition{runSavedView(store)} {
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
	return core.ToolDefinition{Name: "run_saved_view", Description: "Execute a saved library view by ID using its filters and ordering. Returns paginated movies.", Permission: core.PermissionRead, Domain: core.DomainQuery,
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
		}}
}
