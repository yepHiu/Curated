package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"curated-backend/internal/config"
	"curated-backend/internal/upgrade"
)

// runUpgradeMaintenance exposes read-only offline upgrade diagnostics:
// upgrade-status, upgrade-verify, upgrade-rollback-check.
func runUpgradeMaintenance(ctx context.Context, cfg config.Config, action string, out io.Writer) error {
	dbPath, err := filepath.Abs(cfg.DatabasePath)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")

	switch action {
	case "status":
		st, ok, err := upgrade.ReadState(dbPath)
		if err != nil {
			return err
		}
		if !ok {
			return enc.Encode(map[string]any{"recorded": false})
		}
		return enc.Encode(map[string]any{"recorded": true, "state": st})
	case "verify":
		st, ok, err := upgrade.ReadState(dbPath)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("no upgrade state recorded for database")
		}
		before, err := upgrade.CaptureManifest(ctx, st.BackupDBPath, st.BackupConfigPaths)
		if err != nil {
			return fmt.Errorf("capture backup manifest: %w", err)
		}
		after, err := upgrade.CaptureManifest(ctx, dbPath, nil)
		if err != nil {
			return fmt.Errorf("capture current manifest: %w", err)
		}
		report := upgrade.Reconcile(before, after, upgrade.ReconcileRules{
			AllowAnyAddedTable:  true,
			AllowAnyAddedColumn: true,
		})
		return enc.Encode(report)
	case "rollback-check":
		if err := upgrade.CheckRollbackAllowed(dbPath); err != nil {
			return enc.Encode(map[string]any{"allowed": false, "reason": err.Error()})
		}
		return enc.Encode(map[string]any{"allowed": true})
	default:
		return fmt.Errorf("unknown upgrade maintenance action %q", action)
	}
}
