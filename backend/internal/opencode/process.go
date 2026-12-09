// Package opencode manages private OpenCode services for Curated chat and organization sessions.
package opencode

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"curated-backend/internal/version"
)

//go:embed config.json
var configuration []byte

// binary resolves a Server-owned executable or an explicit developer override.
func binary() (string, error) {
	if path := os.Getenv("CURATED_OPENCODE_BIN"); version.Channel == "dev" && path != "" {
		if !filepath.IsAbs(path) {
			return "", errors.New("CURATED_OPENCODE_BIN must be absolute")
		}
		return path, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	name := "opencode"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(filepath.Dir(self), "third_party", "opencode", name)
	if version.Channel == "dev" {
		if _, err := os.Stat(bundled); os.IsNotExist(err) {
			// Resolve only the build checkout, never a directory supplied by a chat request.
			_, source, _, ok := runtime.Caller(0)
			if ok && filepath.IsAbs(source) {
				target := strings.NewReplacer("darwin", "macos", "amd64", "x64").Replace(runtime.GOOS + "-" + runtime.GOARCH)
				return filepath.Join(filepath.Dir(source), "..", "..", "..", ".workspace", "opencode", target, name), nil
			}
		}
	}
	return bundled, nil
}

// RunOrganization starts independent inputs with an empty native history. Only a
// validation correction continues the current item's session.
func (s *Session) RunOrganization(ctx context.Context, question, instructions string, correction bool, discovery, handler http.Handler) (string, error) {
	if !correction {
		s.forgetNative()
	} else if s.id == "" {
		return "", errors.New("missing organization session for correction")
	}
	return s.Run(ctx, question, instructions, "", discovery, handler, func(string) {})
}

// Run binds host authority only for the duration of this turn. The engine may
// run other sessions concurrently, including while this turn is cancelled.
func (s *Session) Run(ctx context.Context, question, instructions, toolset string, discovery, handler http.Handler, progress func(string)) (string, error) {
	if s.host == nil {
		return "", errors.New("missing Server engine")
	}
	if s.service == nil {
		svc, err := s.host.acquire(ctx)
		if err != nil {
			return "", err
		}
		s.service = svc
	}
	svc := s.service
	dir, err := svc.workspace(instructions, toolset, discovery)
	if err != nil {
		return "", err
	}
	if s.id == "" {
		id, err := svc.createSession(ctx, dir)
		if err != nil {
			return "", err
		}
		s.id = id
	}
	turnCtx, cancel := context.WithCancel(ctx)
	unbind := svc.bind(s.id, dir, turnCtx, handler)
	answer, err := svc.prompt(turnCtx, s.id, question, progress)
	cancel()
	unbind()
	if err != nil {
		svc.interrupt(s.id)
	}
	return answer, err
}
