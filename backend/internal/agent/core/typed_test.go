package core

import (
	"context"
	"encoding/json"
	"testing"
)

type typedSampleFilter struct {
	Tag   string `json:"tag,omitempty" desc:"Optional tag"`
	Limit int    `json:"limit,omitempty" min:"1" max:"50" desc:"Max rows"`
}

type typedSampleInput struct {
	Name   string             `json:"name" required:"true" minLen:"1" maxLen:"64" desc:"Item name"`
	Mode   string             `json:"mode,omitempty" enum:"fast,full" desc:"Execution mode"`
	Tags   []string           `json:"tags,omitempty" maxItems:"3" desc:"Tag list"`
	DryRun *bool              `json:"dryRun,omitempty" desc:"Preview without writing"`
	Filter *typedSampleFilter `json:"filter,omitempty" desc:"Nested filter"`
}

func TestRegisterTypedSchemaAndValidation(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	err := RegisterTyped[typedSampleInput](reg, TypedToolMeta{
		Name:        "sample_run",
		Description: "Sample typed tool",
		Permission:  PermissionRead,
		Domain:      DomainQuery,
		Pack:        PackCoreCatalog,
		Annotations: ReadAnnotations(),
	}, func(_ context.Context, _ Call, args typedSampleInput) (Result, error) {
		return Result{OK: true, Data: map[string]any{"name": args.Name, "mode": args.Mode}}, nil
	})
	if err != nil {
		t.Fatalf("RegisterTyped failed: %v", err)
	}
	gw := NewGateway(reg, NewConfirmStore(), nil, func() Settings {
		return Settings{MCPEnabled: true}
	})

	// Missing required field rejected.
	res := gw.Invoke(context.Background(), Call{
		Name:    "sample_run",
		Channel: ChannelMCP,
		Args:    json.RawMessage(`{"mode":"fast"}`),
	})
	if res.OK || res.Error == nil {
		t.Fatalf("expected missing required error, got %+v", res)
	}

	// Unknown field rejected.
	res = gw.Invoke(context.Background(), Call{
		Name:    "sample_run",
		Channel: ChannelMCP,
		Args:    json.RawMessage(`{"name":"ok","bogus":1}`),
	})
	if res.OK || res.Error == nil {
		t.Fatalf("expected unknown field error, got %+v", res)
	}

	// Invalid enum rejected.
	res = gw.Invoke(context.Background(), Call{
		Name:    "sample_run",
		Channel: ChannelMCP,
		Args:    json.RawMessage(`{"name":"ok","mode":"nope"}`),
	})
	if res.OK || res.Error == nil {
		t.Fatalf("expected enum error, got %+v", res)
	}

	// Nested numeric bound enforced.
	res = gw.Invoke(context.Background(), Call{
		Name:    "sample_run",
		Channel: ChannelMCP,
		Args:    json.RawMessage(`{"name":"ok","filter":{"limit":99}}`),
	})
	if res.OK || res.Error == nil {
		t.Fatalf("expected max bound error, got %+v", res)
	}

	// Valid call succeeds.
	res = gw.Invoke(context.Background(), Call{
		Name:    "sample_run",
		Channel: ChannelMCP,
		Args:    json.RawMessage(`{"name":"alpha","mode":"fast","tags":["a","b"],"dryRun":true,"filter":{"limit":10}}`),
	})
	if !res.OK {
		t.Fatalf("expected valid call to succeed, got %+v", res)
	}
	def, _ := reg.Get("sample_run")
	if def.Tier != TierRead {
		t.Fatalf("expected default tier %q, got %q", TierRead, def.Tier)
	}
	if def.Pack != PackCoreCatalog {
		t.Fatalf("expected pack %q, got %q", PackCoreCatalog, def.Pack)
	}
}
