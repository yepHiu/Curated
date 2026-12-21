package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type params struct {
	keyword, id, source string
	season, episode     int
}

// expand 只替换预先校验的标识与序号，搜索词单独作 URL 编码。
func expand(t string, p params) string {
	return strings.NewReplacer("{id}", p.id, "{source}", p.source, "{season}", strconv.Itoa(p.season), "{episode}", strconv.Itoa(p.episode)).Replace(t)
}

// request 所有操作受请求上下文、连接超时和响应大小限制。图片源不接收 API 凭据。
func (s *Service) request(ctx context.Context, endpoint string, body []byte, auth bool, limit int64) ([]byte, error) {
	method := http.MethodGet
	if len(body) > 0 {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrConfig
	}
	req.Header.Set("User-Agent", "yepHiu/Curated/0.1 (metadata prototype)")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth && !s.Ready() {
		return nil, ErrToken
	}
	if auth && s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, ErrOffline
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401, 403:
		return nil, ErrAuth
	case 404:
		return nil, ErrNotFound
	case 429:
		return nil, ErrLimit
	default:
		return nil, ErrOffline
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, ErrResponse
	}
	return data, nil
}

// Probe 使用不带媒体信息的受控请求检查配置的服务入口。
func (s *Service) Probe(ctx context.Context) error {
	if s.Profile.Probe == "" {
		return ErrUnsupported
	}
	_, err := s.document(ctx, Operation{Path: s.Profile.Probe}, params{})
	return err
}

// document 仅支持 GET 和固定的条目搜索 JSON，解析数字时保留大整数 ID。
func (s *Service) document(ctx context.Context, op Operation, p params) (any, error) {
	path := expand(op.Path, p)
	if !validPath(path) {
		return nil, ErrConfig
	}
	values := url.Values{}
	for k, v := range op.Query {
		if v == "{keyword}" {
			values.Set(k, p.keyword)
		} else {
			values.Set(k, expand(v, p))
		}
	}
	endpoint := s.Binding.Origin + path
	if len(values) > 0 {
		endpoint += "?" + values.Encode()
	}
	var body []byte
	if op.KeywordBodyType != 0 {
		payload := struct {
			Keyword string           `json:"keyword"`
			Filter  map[string][]int `json:"filter"`
		}{p.keyword, map[string][]int{"type": {op.KeywordBodyType}}}
		body, _ = json.Marshal(payload)
	}
	data, err := s.request(ctx, endpoint, body, true, 4<<20)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc any
	if dec.Decode(&doc) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, ErrResponse
	}
	// 旧式章节接口在列表外层返回条目 ID。验证后才可读取列表。
	if op.ContainerID != "" && (p.id == "" || text(doc, op.ContainerID) != p.id) {
		return nil, ErrMismatch
	}
	return field(doc, op.Root), nil
}

// Poster 仅允许所选服务的固定取图路径或管理员指定的单一图片源。拒绝跳转和任意外链。
func (s *Service) Poster(ctx context.Context, item Item) ([]byte, error) {
	var target string
	same := s.Profile.PosterPath != ""
	if same {
		if !recordPattern.MatchString(item.ID) || item.Source != s.Binding.Source {
			return nil, ErrMismatch
		}
		path := expand(s.Profile.PosterPath, params{id: item.ID, source: item.Source})
		if !validPath(path) {
			return nil, ErrConfig
		}
		target = s.Binding.Origin + path
	} else {
		origin := s.Binding.ImageOrigin
		if origin == "" || item.image == "" {
			return nil, ErrUnsupported
		}
		path := strings.TrimPrefix(item.image, origin)
		if !validPath(path) {
			return nil, ErrResponse
		}
		target = origin + s.Profile.ImagePrefix + path
	}
	data, err := s.request(ctx, target, nil, same, 5<<20)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 20000000 {
		return nil, ErrResponse
	}
	return data, nil
}
