// Package installmigration provides preflight checks and login setup for independent Windows installers.
package installmigration

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// canonical resolves existing ancestors to catch junctions even for new directories.
func canonical(path string) (string, error) {
	current := filepath.Clean(path)
	tail := []string{}
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		tail = append(tail, filepath.Base(current))
		current = parent
	}
}

// checkProgramTree blocks replacement of folders containing linked paths or user data.
func checkProgramTree(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		// Stop at the first unsafe or unreadable entry.
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("old program contains a linked path (%s); resolve it before upgrading", path)
		}
		if entry.IsDir() {
			return nil
		}
		name := strings.ToLower(entry.Name())
		if strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".sqlite") || strings.HasSuffix(name, ".sqlite3") || name == "library-config.cfg" {
			return fmt.Errorf("old program contains user data/configuration (%s); automatic removal was cancelled", path)
		}
		return nil
	})
}
