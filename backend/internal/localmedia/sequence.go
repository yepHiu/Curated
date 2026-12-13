package localmedia

import (
	"cmp"
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"curated-backend/internal/contracts"
)

// Require an explicit suffix. Never infer an episode from a year or a bare
// number, and never join files across directories or by an imported title.
var sequenceSuffix = regexp.MustCompile(`(?i)^(.+?)(?:[ ._-]+)(?:(?:cd|part)[ ._-]?(\d{1,3})|s(\d{1,2})e(\d{1,3})(?:[ ._-]+.+)?)$`)

func parseSequence(rel string) (string, contracts.LocalSequenceItem) {
	name := filepath.Base(rel)
	var item contracts.LocalSequenceItem
	m := sequenceSuffix.FindStringSubmatch(strings.TrimSuffix(name, filepath.Ext(name)))
	if m == nil || strings.TrimSpace(m[1]) == "" {
		return "", item
	}
	item.FileName = name
	item.PartIndex, _ = strconv.Atoi(m[2])
	item.Season, _ = strconv.Atoi(m[3])
	item.Episode, _ = strconv.Atoi(m[4])
	if item.PartIndex == 0 && item.Episode == 0 {
		return "", contracts.LocalSequenceItem{}
	}
	dir, _ := filepath.Split(rel)
	return dir + m[1], item
}

func (s *Service) Sequence(ctx context.Context, library, movie string) ([]contracts.LocalSequenceItem, error) {
	root, rel, err := s.store.LocalMediaPath(ctx, library, movie)
	if err != nil {
		return nil, err
	}
	prefix, current := parseSequence(rel)
	empty := []contracts.LocalSequenceItem{}
	if prefix == "" {
		return empty, nil
	}
	paths, err := s.store.LocalSequencePaths(ctx, library, root, prefix)
	if err != nil {
		return nil, err
	}
	if paths[movie] != rel {
		return empty, nil
	}
	var items []contracts.LocalSequenceItem
	for id, path := range paths {
		key, item := parseSequence(path)
		if key != prefix || filepath.Dir(path) != filepath.Dir(rel) || (item.Episode > 0) != (current.Episode > 0) {
			continue
		}
		item.ID = id
		items = append(items, item)
	}
	if len(items) < 2 {
		return empty, nil
	}
	order := func(a, b contracts.LocalSequenceItem) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Episode, b.Episode), cmp.Compare(a.PartIndex, b.PartIndex))
	}
	slices.SortFunc(items, order)
	for i := 1; i < len(items); i++ {
		if order(items[i-1], items[i]) == 0 {
			return empty, nil
		}
	}
	return items, nil
}
