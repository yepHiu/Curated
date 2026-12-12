//go:build !unix && !windows

package localmedia

import "os"

func fileIdentity(*os.Root, string, os.FileInfo) string { return "" }
