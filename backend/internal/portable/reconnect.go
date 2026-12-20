package portable

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"curated-backend/internal/storage"
)

// Reconnect updates only previously deferred roots against the live catalog, preserving later edits.
// A retry after the database commit can finish writing the receipt without replaying the snapshot.
func Reconnect(ctx context.Context, base, id string, store *storage.SQLiteStore, chosen Bindings) error {
	receipt, err := ReadReceipt(base, id)
	if err != nil {
		return err
	}
	if len(chosen) == 0 {
		return errors.New("select a deferred root")
	}
	dir := candidateDir(base, id)
	var m Manifest
	if err = readJSON(filepath.Join(dir, catalogFile), &m); err != nil {
		return err
	}
	selections := Bindings{}
	for k := range receipt.Bindings {
		selections[k] = ""
	}
	for k, p := range chosen {
		old, ok := receipt.Bindings[k]
		if !ok || old != "" || p == "" {
			return errors.New("select a deferred root and its directory")
		}
		selections[k] = p
	}
	selected, err := validateBindings(m, selections)
	if err != nil {
		return err
	}
	r, err := Check(ctx, m, selected)
	if err != nil {
		return err
	}
	if r.Conflicts > 0 {
		return fmt.Errorf("directory verification failed: %v", r.Problems)
	}
	refs, err := store.PortablePaths(ctx)
	if err != nil {
		return err
	}
	roots := manifestIdentities(collectRoots(refs))
	used := map[string]string{}
	sourceRoots := manifestIdentities(m.Roots)
	for key, path := range roots {
		if dest := selected[key]; dest != "" {
			path = dest
		}
		src := sourceRoots[key]
		if src == "" {
			src = path
		}
		if err := addBinding(used, src, path); err != nil {
			return err
		}
	}
	changes := []storage.PortablePath{}
	targets := []string{}
	for k := range chosen {
		old := boundPath(dir, k, receipt.Bindings)
		dest := selected[k]
		if roots[k] != old && roots[k] != dest {
			return errors.New("deferred library directory has changed")
		}
		for _, ref := range refs {
			if rel, ok := relative(old, ref.Path); ok {
				changes = append(changes, ref)
				targets = append(targets, filepath.Join(dest, filepath.FromSlash(rel)))
			}
		}
		receipt.Bindings[k] = dest
	}
	revisions, err := targetRevisions(m, selected)
	if err != nil {
		return err
	}
	if err = store.BindPortablePaths(ctx, changes, targets, revisions...); err != nil {
		return err
	}
	receipt.Report.Available += r.Available
	receipt.Report.Deferred -= r.Available
	return writeJSON(filepath.Join(dir, "receipt.json"), receipt)
}
