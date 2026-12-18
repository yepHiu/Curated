//go:build headless

package server

import (
	"context"
	"errors"
)

func desktopUnavailable(context.Context, string) error {
	return errors.New("file manager unavailable on a headless Server")
}

var openDirectoryFn = desktopUnavailable
var revealInFileManagerFn = desktopUnavailable
