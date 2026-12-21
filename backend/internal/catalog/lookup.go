package catalog

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// Item 只持有映射后可供用户复核的数据，图片地址不会直接交给浏览器。
type Item struct {
	ID, Source, Number, Title, Original, Date, Summary, Studio, Rating string
	Tags, People                                                       []string
	Season, Episode                                                    int
	image                                                              string
}

// field 仅读取对象字段，不解释脚本、表达式或函数调用。
func field(obj any, path string) any {
	if path == "" {
		return obj
	}
	for _, key := range strings.Split(path, ".") {
		m, ok := obj.(map[string]any)
		if !ok {
			return nil
		}
		obj = m[key]
	}
	return obj
}

// text 允许简单的空值候补，拒绝将对象、数组或布尔值隐式转为文本。
func text(obj any, path string) string {
	for _, key := range strings.Split(path, "|") {
		if key == "" {
			continue
		}
		switch v := field(obj, key).(type) {
		case string:
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		case json.Number:
			return v.String()
		}
	}
	return ""
}

// labels 兼容字符串数组和对象数组，保留顺序并限制预览条数。
func labels(obj any, path string) []string {
	if path == "" {
		return nil
	}
	key, child, _ := strings.Cut(path, "[].")
	rows, _ := field(obj, key).([]any)
	var out []string
	for _, row := range rows {
		name, _ := row.(string)
		if child != "" {
			name = text(row, child)
		}
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
		if len(out) == 24 {
			break
		}
	}
	return out
}

// accepts 在本地复核条目类型，避免上游忽略筛选时混入其他媒体或特别篇。
func (op Operation) accepts(row any) bool {
	for k, expected := range op.Require {
		if expected == "" || text(row, k) != expected {
			return false
		}
	}
	return true
}

// project 将单条记录映射为预览，核实外部来源及记录键。
func (s *Service) project(row any, f Fields) (Item, error) {
	v := Item{ID: text(row, f.ID), Title: text(row, f.Title), Original: text(row, f.Original),
		Number: text(row, f.Number), Source: text(row, f.Source), Date: text(row, f.Date),
		Studio: text(row, f.Studio), Rating: text(row, f.Rating), Summary: text(row, f.Summary),
		Tags: labels(row, f.Tags), People: labels(row, f.People), image: text(row, f.Image)}
	if !recordPattern.MatchString(v.ID) || v.Title == "" {
		return Item{}, ErrResponse
	}
	if v.Source != s.Binding.Source {
		return Item{}, ErrMismatch
	}
	return v, nil
}

// Search 只提交用户输入的标题或外部编号，禁止 URL 与路径成为查询线索。
func (s *Service) Search(ctx context.Context, keyword string) ([]Item, error) {
	keyword = strings.TrimSpace(keyword)
	_, uriErr := url.ParseRequestURI(keyword)
	if keyword == "" || len(keyword) > 512 || strings.ContainsAny(keyword, "/\\") || uriErr == nil || strings.IndexFunc(keyword, unicode.IsControl) >= 0 {
		return nil, ErrInput
	}
	op := s.Profile.Search
	doc, err := s.document(ctx, op, params{keyword: keyword, source: s.Binding.Source})
	if err != nil {
		return nil, err
	}
	rows, ok := doc.([]any)
	if !ok {
		return nil, ErrResponse
	}
	out := make([]Item, 0, min(len(rows), 20))
	for _, row := range rows {
		if !op.accepts(row) {
			continue
		}
		v, err := s.project(row, op.Fields)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if len(out) == 20 {
			break
		}
	}
	return out, nil
}

// Details 只用来源内的记录键读取详情，服务返回其他条目时停止。
func (s *Service) Details(ctx context.Context, id string) (Item, error) {
	if !recordPattern.MatchString(id) {
		return Item{}, ErrInput
	}
	op := s.Profile.Details
	row, err := s.document(ctx, op, params{id: id, source: s.Binding.Source})
	if err != nil {
		return Item{}, err
	}
	v, err := s.project(row, op.Fields)
	if err != nil {
		return Item{}, err
	}
	if !op.accepts(row) || v.ID != id {
		return Item{}, ErrMismatch
	}
	return v, nil
}

// Episode 支持按季集直接取详情，或在所选番剧条目的本篇列表内按集号唯一定位。
func (s *Service) Episode(ctx context.Context, id string, season, episode int) (Item, error) {
	op := s.Profile.Episode
	if op == nil {
		return Item{}, ErrUnsupported
	}
	if !recordPattern.MatchString(id) || season < 0 || season > 999 || episode < 1 || episode > 99999 || s.Profile.Kind == "anime" && season != 0 {
		return Item{}, ErrInput
	}
	doc, err := s.document(ctx, *op, params{id: id, source: s.Binding.Source, season: season, episode: episode})
	if err != nil {
		return Item{}, err
	}
	rows := []any{doc}
	if op.List {
		var ok bool
		rows, ok = doc.([]any)
		if !ok {
			return Item{}, ErrResponse
		}
	}
	var found Item
	f := op.Fields
	for _, row := range rows {
		if !op.accepts(row) {
			continue
		}
		if f.Parent != "" && text(row, f.Parent) != id {
			return Item{}, ErrMismatch
		}
		if text(row, f.Episode) != strconv.Itoa(episode) || f.Season != "" && text(row, f.Season) != strconv.Itoa(season) {
			if !op.List {
				return Item{}, ErrMismatch
			}
			continue
		}
		if found.ID != "" {
			return Item{}, ErrMismatch
		}
		found, err = s.project(row, f)
		if err != nil {
			return Item{}, err
		}
		found.Season, found.Episode = season, episode
	}
	if found.ID == "" {
		return Item{}, ErrNotFound
	}
	return found, nil
}
