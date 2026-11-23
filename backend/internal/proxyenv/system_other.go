//go:build !windows && !darwin

package proxyenv

import (
	"net/http"
	"net/url"
)

// Headless Unix servers use the launching service's proxy environment.
func platformSystemProxy(req *http.Request) (*url.URL, error) {
	return inheritedEnvironment.ProxyFunc()(req.URL)
}
