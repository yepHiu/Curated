//go:build headless

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"curated-backend/internal/logging"
)

type modeFlags struct{ mode *string }

func registerModeFlags() modeFlags {
	return modeFlags{flag.String("mode", "http", "Run mode: http")}
}

func (opts modeFlags) prepare(_ *string) {
	if *opts.mode != "http" {
		exitWithInitError("unsupported mode", fmt.Errorf("headless Server requires http, got %q", *opts.mode))
	}
}

func (modeFlags) run(ctx context.Context, _ context.CancelFunc, boot *bootstrap) {
	if err := runHTTP(ctx, boot); err != nil && !errors.Is(err, context.Canceled) {
		boot.logger.Fatal("HTTP server error", logging.Error(err))
	}
}

func reportListening(_ *bootstrap, _ string) {}
