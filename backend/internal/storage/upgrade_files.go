package storage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// CheckStartupSource runs under the database lock, before SQLite can create
// a replacement database or open orphaned WAL pages.
func CheckStartupSource(path string) error {
	info, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return nil
	}
	for _, marker := range append(DatabaseSidecars(path), path+".server-id", path+"-journal") {
		if _, err := os.Lstat(marker); err == nil {
			return fmt.Errorf("database missing or empty with existing installation files; reconnect storage or recover the original database before starting")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	if info == nil || !info.Mode().IsRegular() {
		return errors.New("database source is not a regular file")
	}
	return nil
}

// RecoveryFiles contains only installation-local metadata. It must never be
// exported with portable backups or restored to a different Server.
type RecoveryFiles struct{ Config, LibrarySettings, Identity string }

func (files RecoveryFiles) save(dir string) error {
	for name, path := range map[string]string{"server.json": files.Config, "library-config.cfg": files.LibrarySettings, "server-id": files.Identity} {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) && name != "server.json" {
			continue
		}
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, name)
		file, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		if _, err = file.Write(data); err == nil {
			err = file.Sync()
		}
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
		check, err := os.ReadFile(dst)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, check) {
			return fmt.Errorf("recovery copy mismatch for %s", name)
		}
	}
	return nil
}
