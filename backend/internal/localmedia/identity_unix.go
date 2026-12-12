//go:build unix

package localmedia

import (
	"fmt"
	"os"
	"syscall"
)

func fileIdentity(_ *os.Root, _ string, info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Ino == 0 {
		return ""
	}
	return fmt.Sprintf("unix:%x:%x:%d:%d", stat.Dev, stat.Ino, info.Size(), info.ModTime().UnixNano())
}
