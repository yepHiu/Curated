//go:build !windows

package storagehealth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type defaultProbe struct{}

func (defaultProbe) Probe(ctx context.Context, path string) (ProbeResult, error) {
	select {
	case <-ctx.Done():
		return ProbeResult{}, ctx.Err()
	default:
	}

	cleaned := filepath.Clean(strings.TrimSpace(path))
	root := "/"
	if volume := filepath.VolumeName(cleaned); volume != "" {
		root = volume
	}
	out := ProbeResult{
		RootPath:           root,
		RootAvailable:      true,
		DriveType:          "unknown",
		IdentityConfidence: "unknown",
	}

	info, statErr := os.Stat(cleaned)
	switch {
	case statErr == nil:
		out.PathExists = true
		out.PathIsDir = info.IsDir()
		out.PathReadable = pathReadable(cleaned)
		if !out.PathReadable {
			out.PermissionDenied = true
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
			out.VolumeID = fmt.Sprintf("dev:%d", st.Dev)
			out.IdentityConfidence = "medium"
			parent := filepath.Dir(cleaned)
			if parent != cleaned {
				if pInfo, pErr := os.Stat(parent); pErr == nil {
					if pst, pok := pInfo.Sys().(*syscall.Stat_t); pok && pst != nil && pst.Dev != st.Dev {
						// Crossing a device boundary confirms a distinct mountpoint.
						out.IdentityConfidence = "high"
					}
				}
			}
		}
	case errors.Is(statErr, os.ErrNotExist):
		out.PathExists = false
		out.PathReadable = false
	case errors.Is(statErr, os.ErrPermission):
		out.PathExists = true
		out.PathReadable = false
		out.PermissionDenied = true
		out.ErrorMessage = statErr.Error()
	default:
		out.ErrorMessage = statErr.Error()
	}

	return out, nil
}

func pathReadable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}
