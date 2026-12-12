package localmedia

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func fileIdentity(root *os.Root, rel string, info os.FileInfo) string {
	f, err := root.Open(rel)
	if err != nil {
		return ""
	}
	defer f.Close()
	var data windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &data) != nil || data.FileIndexHigh == 0 && data.FileIndexLow == 0 {
		return ""
	}
	return fmt.Sprintf("win:%x:%x:%x:%d:%d:%d", data.VolumeSerialNumber, data.FileIndexHigh, data.FileIndexLow, data.CreationTime.Nanoseconds(), info.Size(), info.ModTime().UnixNano())
}
