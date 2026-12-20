package portable

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"curated-backend/internal/config"
	"curated-backend/internal/storage"
)

// Request is shared by local HTTP management and offline administration.
type Request struct {
	Path      string   `json:"path,omitempty"`
	Bindings  Bindings `json:"bindings,omitempty"`
	Candidate string   `json:"candidate,omitempty"`
	Snapshot  string   `json:"snapshot,omitempty"`
	Confirm   bool     `json:"confirm,omitempty"`
}
type Result struct {
	State       *State   `json:"state,omitempty"`
	Prepared    *Receipt `json:"prepared,omitempty"`
	Receipt     *Receipt `json:"receipt,omitempty"`
	Library     *Summary `json:"library,omitempty"`
	Report      *Report  `json:"report,omitempty"`
	Candidate   string   `json:"candidate,omitempty"`
	Database    string   `json:"database,omitempty"`
	Movies      int      `json:"movies"`
	Suggestions Bindings `json:"suggestions,omitempty"`
}

// Execute runs one explicit operation. Callers serialize mutations against this installation.
func Execute(ctx context.Context, cfg config.Config, store *storage.SQLiteStore, action string, q Request) (Result, error) {
	var out Result
	base := cfg.PortableBasePath
	if base == "" {
		var err error
		base, err = store.PortableDBPath(ctx)
		if err != nil {
			return out, err
		}
	}
	state, err := Status(base)
	if err != nil {
		return out, err
	}
	switch action {
	case "status":
		out.State = &state
		out.Database = cfg.DatabasePath
		out.Movies, err = store.PortableMovieCount(ctx)
		if err == nil && state.Active != Original {
			var receipt Receipt
			receipt, err = ReadReceipt(base, state.Active)
			out.Receipt = &receipt
		}
		if err == nil && state.Prepared != "" {
			var prepared Receipt
			prepared, err = ReadReceipt(base, state.Prepared)
			out.Prepared = &prepared
		}
	case "inventory", "export":
		_, settings := Paths(base, config.DefaultLibrarySettingsPath(), state.Active)
		if err = config.MergeLibrarySettingsFile(&cfg, settings); err != nil {
			return out, err
		}
		var s Summary
		if action == "inventory" {
			s, err = Preview(ctx, store, cfg)
		} else {
			s, err = Export(ctx, store, cfg, q.Path)
		}
		out.Library = &s
	case "inspect", "check", "prepare":
		var m Manifest
		m, err = Inspect(q.Path)
		if err != nil {
			return out, err
		}
		out.Library = &m.Summary
		if action == "inspect" {
			out.Suggestions = suggestBindings(ctx, m)
			break
		}
		if q.Snapshot != m.ID {
			return out, errors.New("selected snapshot changed; inspect again")
		}
		if action == "check" {
			var r Report
			r, err = Check(ctx, m, q.Bindings)
			out.Report = &r
		} else {
			out.Candidate, err = Prepare(ctx, base, m, q.Bindings)
		}
	case "activate", "rollback", "cancel":
		if !q.Confirm {
			return out, errors.New("confirmation required")
		}
		state, err = Schedule(base, action, q.Candidate)
		out.State = &state
	case "reconnect":
		if !q.Confirm || state.Active == Original || state.Active != q.Candidate {
			return out, errors.New("confirm the current library before reconnecting")
		}
		err = Reconnect(ctx, base, state.Active, store, q.Bindings)
	default:
		return out, errors.New("unknown migration operation")
	}
	return out, err
}

// suggestBindings only proposes a directory when a recorded file sample matches on this Server.
func suggestBindings(ctx context.Context, m Manifest) Bindings {
	out := Bindings{}
	parent := filepath.Dir(m.Package)
	for _, root := range m.Roots {
		for _, a := range m.Assets {
			if a.Root != root.Key || !media(a.Ref.Table) || a.Missing {
				continue
			}
			rel, err := localName(a.Relative)
			if err != nil {
				break
			}
			candidates := []string{parent}
			name := filepath.Base(filepath.FromSlash(strings.ReplaceAll(root.Path, "\\", "/")))
			if _, e := localName(name); e == nil && name != "." {
				candidates = append(candidates, filepath.Join(parent, name))
			}
			for _, p := range candidates {
				if !filepath.IsAbs(p) {
					continue
				}
				size, hash, e := inventoryFile(ctx, p, rel, true, "")
				if e == nil && size == a.Size && hash == a.Hash {
					out[root.Key] = p
					break
				}
			}
			break
		}
	}
	return out
}
