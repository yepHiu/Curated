//go:build !windows

package storagehealth

import (
	"fmt"
	"os"
	"syscall"
)

// FileIdentity holds lightweight OS-level file identity metadata used for rename/move detection.
type FileIdentity struct {
	Size     int64
	MtimeNS  int64
	OSFileID string
}

// ReadFileIdentity returns size, mtime (ns), and POSIX dev:ino without reading file contents.
func ReadFileIdentity(path string) (FileIdentity, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileIdentity{}, err
	}
	id := FileIdentity{
		Size:    info.Size(),
		MtimeNS: info.ModTime().UnixNano(),
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		id.OSFileID = fmt.Sprintf("%d:%d", st.Dev, st.Ino)
	}
	return id, nil
}
