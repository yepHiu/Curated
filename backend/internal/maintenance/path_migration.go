package maintenance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"curated-backend/internal/backup"
	"curated-backend/internal/pathmigration"
	"curated-backend/internal/processlock"
	"curated-backend/internal/storage"
	"go.uber.org/zap"
)

func runPathMigration(ctx context.Context, options Options, output io.Writer, apply bool) (runErr error) {
	stage := "validate"
	defer func() {
		if runErr != nil {
			options.Logger.Warn("path_migration.failed", zap.String("stage", stage), zap.Bool("blocked", errors.Is(runErr, ErrPathMigrationBlocked)))
		}
	}()
	if apply && !options.ConfirmPathMigration {
		return errors.New("path-migrate-apply requires -confirm-path-migration")
	}
	mapping, err := pathmigration.NewMapping(options.PathFrom, options.PathTo)
	if err != nil {
		return err
	}
	if _, err := os.Stat(options.DatabasePath); err != nil {
		return fmt.Errorf("inspect path migration database: %w", err)
	}
	stage = "lock"
	lock, err := processlock.Acquire(options.DatabasePath + ".runtime.lock")
	if err != nil {
		if errors.Is(err, processlock.ErrAlreadyLocked) {
			return fmt.Errorf("Curated is still using the database; fully exit the app before path migration: %w", err)
		}
		return fmt.Errorf("acquire offline path migration lock: %w", err)
	}
	defer func() { _ = lock.Release() }()
	if err = resolveActive(&options); err != nil {
		return err
	}

	stage = "source_integrity"
	store, err := storage.NewSQLiteStore(options.DatabasePath)
	if err != nil {
		return fmt.Errorf("open path migration database: %w", err)
	}
	defer func() { _ = store.Close() }()
	if _, err := store.CheckIntegrity(ctx); err != nil {
		return fmt.Errorf("path migration source integrity: %w", err)
	}
	pathOptions := storage.PathMigrationOptions{
		Mapping:      mapping,
		AllowMissing: options.AllowMissingPaths,
		Now:          options.Now,
	}
	stage = "plan"
	plan, err := store.PlanPathMigration(ctx, pathOptions)
	if err != nil {
		return err
	}
	options.Logger.Info("path_migration.planned", zap.Bool("canApply", plan.CanApply), zap.Int("affectedRows", plan.AffectedRows),
		zap.Int("missingTargets", plan.MissingTargets), zap.Int("uncheckedTargets", plan.UncheckedTargets), zap.Int("conflicts", len(plan.Conflicts)),
		zap.Int("targetErrors", plan.TargetErrors), zap.Int("invalidStoredPaths", plan.InvalidStoredPaths), zap.Bool("allowMissing", plan.AllowMissing))
	if !apply {
		if err := writeJSON(output, map[string]any{
			"action":       ActionPathMigratePlan,
			"databasePath": options.DatabasePath,
			"plan":         plan,
		}); err != nil {
			return err
		}
		if !plan.CanApply {
			return ErrPathMigrationBlocked
		}
		return nil
	}
	if !plan.CanApply {
		if err := writeJSON(output, map[string]any{
			"action":       ActionPathMigrateApply,
			"databasePath": options.DatabasePath,
			"plan":         plan,
		}); err != nil {
			return err
		}
		return ErrPathMigrationBlocked
	}
	stage = "backup_create"
	absBackupPath, err := requiredAbsolutePath("-backup-path", options.BackupPath)
	if err != nil {
		return err
	}
	manifest, err := backup.Create(ctx, backup.CreateOptions{
		Store:             store,
		DestinationPath:   absBackupPath,
		LibraryConfigPath: options.LibraryConfigPath,
		AppVersion:        options.AppVersion,
		AppChannel:        options.AppChannel,
		Now:               options.Now,
	})
	if err != nil {
		return fmt.Errorf("create pre-migration backup: %w", err)
	}
	stage = "backup_verify"
	verification, err := backup.Verify(ctx, absBackupPath)
	if err != nil {
		return fmt.Errorf("verify pre-migration backup: %w", err)
	}
	if !verification.Valid {
		return fmt.Errorf("verify pre-migration backup: %w", ErrVerificationFailed)
	}
	options.Logger.Info("path_migration.backup_verified", zap.Int("files", len(manifest.Files)))
	stage = "apply"
	pathOptions.BackupPath = absBackupPath
	result, err := store.ApplyPathMigration(ctx, pathOptions)
	if err != nil {
		if errors.Is(err, storage.ErrPathMigrationBlocked) {
			if writeErr := writeJSON(output, map[string]any{
				"action":       ActionPathMigrateApply,
				"databasePath": options.DatabasePath,
				"backupPath":   absBackupPath,
				"migration":    result,
			}); writeErr != nil {
				return writeErr
			}
			return ErrPathMigrationBlocked
		}
		return err
	}
	columns := map[string]int{}
	for _, column := range result.Plan.Columns {
		if column.AffectedRows > 0 {
			columns[column.Table+"."+column.Column] = column.AffectedRows
		}
	}
	options.Logger.Info("path_migration.committed", zap.String("auditId", result.AuditID), zap.Int("appliedRows", result.AppliedRows), zap.Any("columns", columns))
	stage = "post_commit_integrity"
	if _, err := store.CheckIntegrity(ctx); err != nil {
		return fmt.Errorf("post-migration integrity check failed; restore from %s: %w", absBackupPath, err)
	}
	stage = "output"
	return writeJSON(output, map[string]any{
		"action":       ActionPathMigrateApply,
		"databasePath": options.DatabasePath,
		"backupPath":   absBackupPath,
		"manifest":     manifest,
		"verification": verification,
		"migration":    result,
		"message":      "path migration applied and audited",
	})
}
