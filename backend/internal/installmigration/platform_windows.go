//go:build windows

package installmigration

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const componentKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.%s_is1`
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// componentDirectory verifies the registered location before changing a login entry.
func componentDirectory(name string) (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, fmt.Sprintf(componentKey, name), registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", err
	}
	defer key.Close()
	dir, _, err := key.GetStringValue("InstallLocation")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("invalid %s installation location", name)
	}
	return dir, nil
}
