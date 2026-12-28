package tools

import (
	"context"
	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
	"errors"
)

func registerSelectionTool(reg *core.Registry, ext MCPExtendedCapabilities) error {
	type input struct {
		Code   string `json:"code" required:"true" minLen:"1" maxLen:"32" desc:"Group code only, e.g. FR-K7M4-P2Q8"`
		Offset int    `json:"offset,omitempty" min:"0" max:"100"`
		Limit  int    `json:"limit,omitempty" min:"1" max:"50"`
	}
	return core.RegisterTyped[input](reg, core.TypedToolMeta{Name: "selections_resolve", Description: "Resolve a Curated group code (MV movies, FR frames, CM comics, PH photos, AC actors, WL wishlist). Use the fixed 1-based index, never page positions. Follow nextOffset. Pass target to the corresponding tools; ask which group if ambiguous. Before editing recheck requested indices and skip unavailable items. Never substitute by name or search. Resolving alone does not authorize edits.", Permission: core.PermissionRead, Domain: core.DomainQuery, Pack: core.PackCoreCatalog, Annotations: core.ReadAnnotations()}, func(ctx context.Context, call core.Call, args input) (core.Result, error) {
		if args.Limit == 0 {
			args.Limit = 20
		}
		p, err := ext.ResolveSelection(ctx, args.Code, args.Offset, args.Limit)
		if errors.Is(err, contracts.ErrSelectionDisabled) {
			return mcpErr(core.ErrCodePackDisabled, "Selection access disabled", "Check the resource pack and library settings."), nil
		}
		if err != nil {
			return mcpErr(core.ErrCodeNotFound, "Selection unavailable", "Ask the user to copy a fresh reference from the same server."), nil
		}
		// Never return preview media URLs or unrequested metadata to the agent.
		for i := range p.Items {
			item := &p.Items[i]
			item.Thumbnail = ""
			if p.Kind != "wishlist" {
				item.Label = ""
				item.Caption = ""
			}
		}
		return core.Result{OK: true, Data: p}, nil
	})
}
