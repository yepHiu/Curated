// Package catalog previews metadata through trusted, declarative HTTP profiles.
// It has no access to library storage, Desktop or site-specific SDKs.
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// 仅向调用方暴露稳定错误，不包含凭据、地址、查询词或上游正文。
var (
	ErrConfig      = errors.New("invalid_profile")
	ErrInput       = errors.New("invalid_input")
	ErrToken       = errors.New("missing_token")
	ErrAuth        = errors.New("access_denied")
	ErrNotFound    = errors.New("not_found")
	ErrLimit       = errors.New("rate_limited")
	ErrOffline     = errors.New("unavailable")
	ErrResponse    = errors.New("invalid_response")
	ErrMismatch    = errors.New("identity_mismatch")
	ErrUnsupported = errors.New("unsupported")
)

// Binding 由本机管理员指定。描述文件不选择主机、凭据或来源授权。
type Binding struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Profile     string `json:"profile"`
	Origin      string `json:"origin"`
	ImageOrigin string `json:"imageOrigin,omitempty"`
	Source      string `json:"source,omitempty"`
}

// Fields 只允许读取简单字段路径，竖线表示空值时的候补路径。
type Fields struct {
	ID       string `json:"id"`
	Source   string `json:"source,omitempty"`
	Number   string `json:"number,omitempty"`
	Title    string `json:"title"`
	Original string `json:"original,omitempty"`
	Date     string `json:"date,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Studio   string `json:"studio,omitempty"`
	Tags     string `json:"tags,omitempty"`
	People   string `json:"people,omitempty"`
	Rating   string `json:"rating,omitempty"`
	Image    string `json:"image,omitempty"`
	Season   string `json:"season,omitempty"`
	Episode  string `json:"episode,omitempty"`
	Parent   string `json:"parent,omitempty"`
}

// Operation 将一个只读动作绑定到相对路径，只有搜索可以使用固定结构的关键词 JSON。
type Operation struct {
	Path            string            `json:"path"`
	Query           map[string]string `json:"query,omitempty"`
	Require         map[string]string `json:"require,omitempty"`
	KeywordBodyType int               `json:"keywordBodyType,omitempty"`
	ContainerID     string            `json:"containerId,omitempty"`
	Root            string            `json:"root,omitempty"`
	List            bool              `json:"list,omitempty"`
	Fields          Fields            `json:"fields"`
}

// Profile 对不同媒体类型使用独立配置，避免剧集 ID 和电影 ID 混用。
type Profile struct {
	Version       int        `json:"version"`
	Kind          string     `json:"kind"`
	RequiresToken bool       `json:"requiresToken,omitempty"`
	Probe         string     `json:"probe,omitempty"`
	Search        Operation  `json:"search"`
	Details       Operation  `json:"details"`
	Episode       *Operation `json:"episode,omitempty"`
	ImagePrefix   string     `json:"imagePrefix,omitempty"`
	PosterPath    string     `json:"posterPath,omitempty"`
}

// Service 是只供 Server 内部使用的单个连接。
type Service struct {
	Binding Binding
	Profile Profile
	token   string
	client  *http.Client
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
var recordPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
var pathPattern = regexp.MustCompile(`^(/[a-zA-Z0-9_.-]+)+$`)

// validPath 排除绝对地址、转义和目录跳转，路径变量只能占用单段。
func validPath(path string) bool {
	if !pathPattern.MatchString(path) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

// validOrigin 仅允许明确的 HTTPS 源，或开发机回环 HTTP 源。
func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || raw != u.Scheme+"://"+u.Host {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

// readJSON 限制大小，拒绝拼写错误和多份串接配置。
func readJSON(path string, out any) error {
	f, err := os.Open(path)
	if err != nil {
		return ErrConfig
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(data) > 65536 {
		return ErrConfig
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return ErrConfig
	}
	return nil
}

// Load 从专用目录加载已明确列出的连接，凭据只从连接自己的环境变量取得。
func Load(dir string) ([]*Service, error) {
	var bindings []Binding
	if !filepath.IsAbs(dir) || readJSON(filepath.Join(dir, "connections.json"), &bindings) != nil || len(bindings) > 32 {
		return nil, ErrConfig
	}
	services := make([]*Service, 0, len(bindings))
	seen := map[string]bool{}
	for i, b := range bindings {
		var p Profile
		if !keyPattern.MatchString(b.ID) || seen[b.ID] ||
			!keyPattern.MatchString(b.Profile) || strings.TrimSpace(b.Name) == "" || !validOrigin(b.Origin) ||
			b.ImageOrigin != "" && !validOrigin(b.ImageOrigin) || b.Source != "" && !recordPattern.MatchString(b.Source) ||
			readJSON(filepath.Join(dir, b.Profile+".json"), &p) != nil || !p.valid(b) {
			return nil, fmt.Errorf("connection %d: %w", i+1, ErrConfig)
		}
		seen[b.ID] = true
		services = append(services, &Service{Binding: b, Profile: p, token: os.Getenv("CURATED_CATALOG_" + strings.ToUpper(b.ID) + "_TOKEN"), client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: rejectRedirect}})
	}
	return services, nil
}

// rejectRedirect 保持管理员指定的请求边界，凭据不随重定向转发。
func rejectRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// valid 校验动作与媒体类型的组合，要求详情能验证来源内记录身份。
func (p Profile) valid(b Binding) bool {
	if p.Version != 1 || p.Kind != "movie" && p.Kind != "tv" && p.Kind != "anime" || p.Probe != "" && !validPath(p.Probe) {
		return false
	}
	if !p.Search.List || p.Details.List || p.Details.KeywordBodyType != 0 || !strings.Contains(p.Details.Path, "{id}") {
		return false
	}
	if p.Search.KeywordBodyType < 0 || p.Search.KeywordBodyType > 6 {
		return false
	}
	if p.ImagePrefix != "" && !validPath(p.ImagePrefix) {
		return false
	}
	if p.PosterPath != "" && !validPath(expand(p.PosterPath, params{id: "1", source: b.Source})) {
		return false
	}
	ops := []Operation{p.Search, p.Details}
	if ep := p.Episode; ep != nil {
		if p.Kind == "movie" || ep.KeywordBodyType != 0 || ep.Fields.Episode == "" || p.Kind == "tv" && ep.Fields.Season == "" {
			return false
		}
		ops = append(ops, *ep)
	}
	for _, op := range ops {
		if op.Fields.ID == "" || op.Fields.Title == "" || !validPath(expand(op.Path, params{id: "1", source: b.Source, season: 1, episode: 1})) {
			return false
		}
		for _, value := range op.Query {
			if value == "{source}" && b.Source == "" {
				return false
			}
		}
	}
	return true
}

// Ready 仅判断本机必需配置是否存在，不代替上游授权检查。
func (s *Service) Ready() bool { return !s.Profile.RequiresToken || s.token != "" }
