package proxyenv

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"time"
)

// scutil reports the active network service, without requiring cgo in Server builds.
func platformSystemProxy(req *http.Request) (*url.URL, error) {
	ctx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		return nil, fmt.Errorf("read macOS system proxy: %w", err)
	}
	return macSystemProxy(req.URL, string(out))
}
