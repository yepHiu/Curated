//go:build !headless

package server

import "curated-backend/internal/shellopen"

var (
	openDirectoryFn       = shellopen.OpenDirectory
	revealInFileManagerFn = shellopen.RevealInFileManager
)
