package maintenance

import (
	"context"
	"errors"
	"io"
	"os"

	"curated-backend/internal/backup"
	"curated-backend/internal/processlock"
	"curated-backend/internal/storage"
)

func runChatArchive(ctx context.Context, opts Options, output io.Writer, action string) error {
	if output == nil {
		return errors.New("maintenance output writer is required")
	}
	if action == ActionChatClear && !opts.ConfirmChatClear {
		return errors.New("chat-clear requires -confirm-chat-clear")
	}
	if _, err := os.Stat(opts.DatabasePath); err != nil {
		return err
	}
	lock, err := processlock.Acquire(opts.DatabasePath + ".runtime.lock")
	if err != nil {
		return err
	}
	defer lock.Release()
	if err = resolveActive(&opts); err != nil {
		return err
	}
	store, err := storage.NewSQLiteStore(opts.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()
	if action == ActionChatExport {
		path, err := requiredAbsolutePath("-chat-path", opts.ChatPath)
		if err != nil {
			return err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		err = store.ExportChatArchive(ctx, file)
		if err == nil {
			err = file.Sync()
		}
		if err = errors.Join(err, file.Close()); err != nil {
			_ = os.Remove(path)
			return err
		}
		return writeJSON(output, map[string]any{"action": action, "chatPath": path})
	}
	path, err := requiredAbsolutePath("-backup-path", opts.BackupPath)
	if err != nil {
		return err
	}
	if _, err = backup.Create(ctx, backup.CreateOptions{
		Store:             store,
		DestinationPath:   path,
		LibraryConfigPath: opts.LibraryConfigPath,
		AppVersion:        opts.AppVersion,
		AppChannel:        opts.AppChannel,
		Now:               opts.Now,
	}); err != nil {
		return err
	}
	verification, err := backup.Verify(ctx, path)
	if err != nil {
		return err
	}
	if !verification.Valid {
		return ErrVerificationFailed
	}
	count, err := store.ClearChatArchive(ctx)
	if err != nil {
		return err
	}
	return writeJSON(output, map[string]any{"action": action, "backupPath": path, "clearedSessions": count})
}
