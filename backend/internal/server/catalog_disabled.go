//go:build !metadata_lab || !no_scraper || release

package server

import "net/http"

// registerCatalogLab 在常规、内置刮削和正式发行构建中不注册任何实验路由。
func registerCatalogLab(*http.ServeMux) {}
