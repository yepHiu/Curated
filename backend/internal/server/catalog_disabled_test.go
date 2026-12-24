//go:build !metadata_lab || !no_scraper || release

package server

import (
	"net/http"
	"testing"
)

// TestMetadataLabExcluded 确保即使设置了实验环境变量，普通和发行构建仍无此路由。
func TestMetadataLabExcluded(t *testing.T) {
	t.Setenv("CURATED_CATALOG_DIR", t.TempDir())
	srv, _ := newAuthTestServer(t)
	res, err := srv.Client().Get(srv.URL + "/api/metadata-lab")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatal(res.StatusCode)
	}
}
