package storage

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"curated-backend/internal/contracts"
)

// BookRecognitionIndex 是一次整理任务内共享的只读统计，不保存其它作品的完整标题。
type BookRecognitionIndex struct {
	prefixes map[string]int
	names    map[string]bookNameHint
}

type bookNameHint struct {
	Name              string `json:"name"`
	AuthorBooks       int    `json:"authorBooks,omitempty"`
	CircleBooks       int    `json:"circleBooks,omitempty"`
	ModelBooks        int    `json:"modelBooks,omitempty"`
	PhotographerBooks int    `json:"photographerBooks,omitempty"`
	ActorNameMatch    bool   `json:"actorNameMatch,omitempty"`
}

// BookRecognitionHints 只投影本书原文中的片段，不能把别名对应的主名或其它书名送给模型。
type BookRecognitionHints struct {
	Prefix      string         `json:"prefix,omitempty"`
	PrefixBooks int            `json:"prefixBooks,omitempty"`
	Names       []bookNameHint `json:"names,omitempty"`
}

var comicPrefix = regexp.MustCompile(`^[\s　]*(?:[(（][^)）]{1,60}[)）][\s　]*)?(\[[^\]]{1,120}\]|［[^］]{1,120}］|【[^】]{1,120}】)`)

// NewBookRecognitionIndex 逐行聚合在库作品的原始署名位置和已确认角色，排除已移除路径、未确认提案与私人字段。
func (s *SQLiteStore) NewBookRecognitionIndex(ctx context.Context, kind string) (*BookRecognitionIndex, error) {
	table, err := bookMetadataTable(kind)
	if err != nil {
		return nil, err
	}
	index := &BookRecognitionIndex{prefixes: make(map[string]int), names: make(map[string]bookNameHint)}
	query := `SELECT title,metadata_json FROM ` + table + ` WHERE detached=0`
	if kind == "photo" {
		query += ` AND metadata_json <> '{}'`
	}
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var title string
		var m contracts.BookMetadata
		if err := rows.Scan(&title, &bookMetadataScanner{target: &m}); err != nil {
			return nil, err
		}
		if kind == "comic" {
			if match := comicPrefix.FindStringSubmatch(title); match != nil {
				index.prefixes[match[1]]++
			}
			for _, credit := range m.Authors {
				h := index.names[credit.Name]
				h.AuthorBooks++
				index.names[credit.Name] = h
			}
			for _, credit := range m.Circles {
				h := index.names[credit.Name]
				h.CircleBooks++
				index.names[credit.Name] = h
			}
		} else {
			for _, credit := range m.Models {
				h := index.names[credit.Name]
				h.ModelBooks++
				index.names[credit.Name] = h
			}
			for _, credit := range m.Photographers {
				h := index.names[credit.Name]
				h.PhotographerBooks++
				index.names[credit.Name] = h
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if kind == "comic" {
		return index, nil
	}
	actors, err := s.db.QueryContext(ctx, `SELECT name FROM actors UNION ALL SELECT alias FROM actor_aliases`)
	if err != nil {
		return nil, err
	}
	defer actors.Close()
	for actors.Next() {
		var name string
		if err := actors.Scan(&name); err != nil {
			return nil, err
		}
		if n := utf8.RuneCountInString(name); n >= 3 && n <= 120 {
			h := index.names[name]
			h.ActorNameMatch = true
			index.names[name] = h
		}
	}
	return index, actors.Err()
}

// HintsFor 仅保留原文精确命中的候选。长名优先，但保留同一标题内可能署名的多个人。
func (index *BookRecognitionIndex) HintsFor(title, file string) BookRecognitionHints {
	var hints BookRecognitionHints
	if index == nil {
		return hints
	}
	if match := comicPrefix.FindStringSubmatch(title); match != nil && index.prefixes[match[1]] > 0 {
		hints.Prefix = match[1]
		hints.PrefixBooks = index.prefixes[match[1]]
	}
	for name, h := range index.names {
		if name != "" && (strings.Contains(title, name) || strings.Contains(file, name)) {
			h.Name = name
			hints.Names = append(hints.Names, h)
		}
	}
	// 以原文长度和字典序排序，避免 map 遍历顺序影响同一批次的结果。
	slices.SortFunc(hints.Names, func(a, b bookNameHint) int {
		if delta := utf8.RuneCountInString(b.Name) - utf8.RuneCountInString(a.Name); delta != 0 {
			return delta
		}
		return strings.Compare(a.Name, b.Name)
	})
	hints.Names = hints.Names[:min(12, len(hints.Names))]
	return hints
}
