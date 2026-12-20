// Package maintenance exposes explicit CLI-safe maintenance workflows.
package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"curated-backend/internal/backup"
	"curated-backend/internal/portable"
	"curated-backend/internal/processlock"
	"curated-backend/internal/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	ActionChatExport       = "chat-export"
	ActionChatClear        = "chat-clear"
	ActionBackupCreate     = "backup-create"
	ActionBackupVerify     = "backup-verify"
	ActionBackupPreflight  = "backup-preflight"
	ActionBackupRestore    = "backup-restore"
	ActionPathMigratePlan  = "path-migrate-plan"
	ActionPathMigrateApply = "path-migrate-apply"
)

var (
	ErrVerificationFailed   = errors.New("backup verification failed")
	ErrPreflightFailed      = errors.New("backup restore preflight failed")
	ErrPathMigrationBlocked = errors.New("path migration plan is blocked")
)

// Options configures one non-interactive maintenance action.
type Options struct {
	Logger               *zap.Logger
	Action               string
	BackupPath           string
	DatabasePath         string
	LibraryConfigPath    string
	AppVersion           string
	AppChannel           string
	ChatPath             string
	ConfirmChatClear     bool
	ConfirmRestore       bool
	PathFrom             string
	PathTo               string
	AllowMissingPaths    bool
	ConfirmPathMigration bool
	Now                  func() time.Time
}

// Run performs one action and writes a machine-readable JSON result.
func Run(ctx context.Context, options Options, output io.Writer) error {
	action := strings.TrimSpace(options.Action)
	switch action {
	case ActionChatExport, ActionChatClear, ActionBackupCreate, ActionBackupVerify, ActionBackupPreflight, ActionBackupRestore, ActionPathMigratePlan, ActionPathMigrateApply:
	default:
		return fmt.Errorf("unknown maintenance action %q", action)
	}
	if options.Logger == nil {
		options.Logger = zap.NewNop()
	}
	options.Logger = options.Logger.With(zap.String("action", action), zap.String("operationId", uuid.NewString()))
	started := time.Now()
	options.Logger.Info("maintenance.started")
	err := runAction(ctx, action, options, output)
	elapsed := zap.Int64("duration_ms", time.Since(started).Milliseconds())
	if err != nil {
		options.Logger.Warn("maintenance.failed", elapsed)
	} else {
		options.Logger.Info("maintenance.completed", elapsed)
	}
	return err
}

// resolveActive is called under the original installation lock for offline writes.
func resolveActive(o *Options) error {
	s, err := portable.Status(o.DatabasePath)
	if err != nil {
		return err
	}
	o.DatabasePath, o.LibraryConfigPath = portable.Paths(o.DatabasePath, o.LibraryConfigPath, s.Active)
	return nil
}

func runAction(ctx context.Context, action string, options Options, output io.Writer) error {
	if action == ActionBackupCreate || action == ActionBackupPreflight {
		if err := resolveActive(&options); err != nil {
			return err
		}
	}
	switch action {
	case ActionChatExport, ActionChatClear:
		return runChatArchive(ctx, options, output, action)
	case ActionBackupCreate:
		absBackupPath, err := requiredAbsolutePath("-backup-path", options.BackupPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(options.DatabasePath); err != nil {
			return fmt.Errorf("inspect source database: %w", err)
		}
		store, err := storage.NewSQLiteStore(options.DatabasePath)
		if err != nil {
			return fmt.Errorf("open source database: %w", err)
		}
		manifest, createErr := backup.Create(ctx, backup.CreateOptions{
			Store:             store,
			DestinationPath:   absBackupPath,
			LibraryConfigPath: options.LibraryConfigPath,
			AppVersion:        options.AppVersion,
			AppChannel:        options.AppChannel,
			Now:               options.Now,
		})
		closeErr := store.Close()
		if createErr != nil {
			return createErr
		}
		if closeErr != nil {
			return fmt.Errorf("close source database: %w", closeErr)
		}
		options.Logger.Info("backup.created", zap.Int("files", len(manifest.Files)), zap.Int("migrations", len(manifest.SchemaMigrations)))
		return writeJSON(output, map[string]any{
			"action":     action,
			"backupPath": absBackupPath,
			"manifest":   manifest,
		})
	case ActionBackupVerify:
		absBackupPath, err := requiredAbsolutePath("-backup-path", options.BackupPath)
		if err != nil {
			return err
		}
		verification, err := backup.Verify(ctx, absBackupPath)
		if err != nil {
			return err
		}
		options.Logger.Info("backup.verified", zap.Bool("valid", verification.Valid), zap.Int("errors", len(verification.Errors)))
		if err := writeJSON(output, map[string]any{
			"action":       action,
			"backupPath":   absBackupPath,
			"verification": verification,
		}); err != nil {
			return err
		}
		if !verification.Valid {
			return ErrVerificationFailed
		}
		return nil
	case ActionBackupPreflight:
		absBackupPath, err := requiredAbsolutePath("-backup-path", options.BackupPath)
		if err != nil {
			return err
		}
		preflight, err := backup.PreflightRestore(ctx, backup.PreflightOptions{
			BackupPath:     absBackupPath,
			TargetDatabase: options.DatabasePath,
			TargetConfig:   options.LibraryConfigPath,
			Now:            options.Now,
		})
		if err != nil {
			return err
		}
		options.Logger.Info("backup.preflight", zap.Bool("canRestore", preflight.CanRestore), zap.Int("errors", len(preflight.Errors)))
		if err := writeJSON(output, map[string]any{
			"action":     action,
			"backupPath": absBackupPath,
			"preflight":  preflight,
		}); err != nil {
			return err
		}
		if !preflight.CanRestore {
			return ErrPreflightFailed
		}
		return nil
	case ActionBackupRestore:
		absBackupPath, err := requiredAbsolutePath("-backup-path", options.BackupPath)
		if err != nil {
			return err
		}
		lock, err := processlock.Acquire(options.DatabasePath + ".runtime.lock")
		if err != nil {
			if errors.Is(err, processlock.ErrAlreadyLocked) {
				return fmt.Errorf("Curated is still using the target database; fully exit the app before restore: %w", err)
			}
			return fmt.Errorf("acquire offline restore lock: %w", err)
		}
		defer func() { _ = lock.Release() }()
		if err = resolveActive(&options); err != nil {
			return err
		}
		restored, err := backup.Restore(ctx, backup.RestoreOptions{
			PreflightOptions: backup.PreflightOptions{
				BackupPath:     absBackupPath,
				TargetDatabase: options.DatabasePath,
				TargetConfig:   options.LibraryConfigPath,
				Now:            options.Now,
			},
			Confirm: options.ConfirmRestore,
		})
		if err != nil {
			return err
		}
		options.Logger.Info("backup.restored", zap.Int("files", len(restored.Manifest.Files)), zap.Bool("databaseRollbackAvailable", restored.DatabaseRollbackPath != ""))
		return writeJSON(output, map[string]any{
			"action":     action,
			"backupPath": absBackupPath,
			"restore":    restored,
		})
	case ActionPathMigratePlan:
		return runPathMigration(ctx, options, output, false)
	case ActionPathMigrateApply:
		return runPathMigration(ctx, options, output, true)
	default:
		return fmt.Errorf("unknown maintenance action %q", action)
	}
}

func requiredAbsolutePath(flagName, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%s is required for this maintenance action", flagName)
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", flagName, err)
	}
	return absPath, nil
}

func writeJSON(output io.Writer, value any) error {
	if output == nil {
		return errors.New("maintenance output writer is required")
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("write maintenance result: %w", err)
	}
	return nil
}
