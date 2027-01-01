//go:build windows

package storagehealth

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// FileIdentity holds lightweight OS-level file identity metadata used for rename/move detection.
type FileIdentity struct {
	Size     int64
	MtimeNS  int64
	OSFileID string
}

// ReadFileIdentity opens files and directories for attributes only and returns size, mtime (ns), and NTFS/FAT volSerial:idxHi:idxLo without reading file contents.
func ReadFileIdentity(path string) (FileIdentity, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileIdentity{}, err
	}
	id := FileIdentity{
		Size:    info.Size(),
		MtimeNS: info.ModTime().UnixNano(),
	}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return id, nil
	}
	handle, err := windows.CreateFile(
		ptr,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return id, nil
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &fi); err == nil {
		id.OSFileID = fmt.Sprintf("%08X:%08X:%08X", fi.VolumeSerialNumber, fi.FileIndexHigh, fi.FileIndexLow)
	}
	return id, nil
}
