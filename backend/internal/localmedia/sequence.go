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
	"curated-backend/internal/storage"
)

var sequenceSuffix = regexp.MustCompile(`(?i)^(.+?)(?:[ ._-]+)(?:(?:cd|part)[ ._-]?(\d{1,3})|s(\d{1,2})e(\d{1,3})(?:[ ._-]+.+)?)$`)
var seasonFolder = regexp.MustCompile(`(?i)^(?:season[ ._-]*|s)(\d{1,2})$`)

type sequenceKey struct {
	dir, title       string
	nested, episodes bool
}

// Only explicitly numbered episodes may cross matching season folders.
// A conflicting season number is ambiguous even if the title matches.
func parseSequence(rel string) (sequenceKey, contracts.LocalSequenceItem) {
	name := filepath.Base(rel)
	m := sequenceSuffix.FindStringSubmatch(strings.TrimSuffix(name, filepath.Ext(name)))
	if m == nil || strings.TrimSpace(m[1]) == "" {
		return sequenceKey{}, contracts.LocalSequenceItem{}
	}
	item := contracts.LocalSequenceItem{FileName: name}
	item.PartIndex, _ = strconv.Atoi(m[2])
	item.Season, _ = strconv.Atoi(m[3])
	item.Episode, _ = strconv.Atoi(m[4])
	if item.PartIndex == 0 && item.Episode == 0 {
		return sequenceKey{}, contracts.LocalSequenceItem{}
	}
	key := sequenceKey{dir: filepath.Dir(rel), title: m[1], episodes: item.Episode > 0}
	if key.episodes {
		if match := seasonFolder.FindStringSubmatch(filepath.Base(key.dir)); match != nil {
			season, _ := strconv.Atoi(match[1])
			if season != item.Season {
				return sequenceKey{}, contracts.LocalSequenceItem{}
			}
			key.nested = true
			key.dir = filepath.Dir(key.dir)
		}
	}
	return key, item
}

func orderSequence(items []contracts.LocalSequenceItem) bool {
	order := func(a, b contracts.LocalSequenceItem) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Episode, b.Episode), cmp.Compare(a.PartIndex, b.PartIndex))
	}
	slices.SortFunc(items, order)
	for i := 1; i < len(items); i++ {
		if order(items[i-1], items[i]) == 0 {
			return false
		}
	}
	return len(items) > 0 && len(items) <= 2000
}

func (s *Service) Sequence(ctx context.Context, library, movie string) ([]contracts.LocalSequenceItem, error) {
	root, rel, err := s.store.LocalMediaPath(ctx, library, movie)
	if err != nil {
		return nil, err
	}
	key, _ := parseSequence(rel)
	empty := []contracts.LocalSequenceItem{}
	if key.title == "" {
		return empty, nil
	}
	prefix := filepath.Join(key.dir, key.title)
	if key.nested {
		prefix = ""
		if key.dir != "." {
			prefix = key.dir + string(filepath.Separator)
		}
	}
	var items []contracts.LocalSequenceItem
	found := false
	err = s.store.VisitLocalSequence(ctx, library, root, prefix, "", key.episodes, func(file storage.LocalSequenceFile) {
		k, item := parseSequence(file.Relative)
		if k != key || len(items) > 2000 {
			return
		}
		if file.ID == movie && file.Relative == rel {
			found = true
		}
		item.ID = file.ID
		item.Title = file.Title
		item.Position = file.Position
		item.Duration = file.Duration
		items = append(items, item)
	})
	if err != nil {
		return nil, err
	}
	if !found || (!key.episodes && len(items) < 2) || !orderSequence(items) {
		return empty, nil
	}
	return items, nil
}

// Series are derived from the current index. The first episode is a handle
// for opening the sequence, never a replacement for individual movie IDs.
func (s *Service) Series(ctx context.Context, library, query, viewID string, limit, offset int) ([]contracts.LocalSeries, int, error) {
	if limit < 1 || limit > 200 || offset < 0 {
		return nil, 0, storage.ErrLibraryInvalid
	}
	type group struct {
		library, root string
		key           sequenceKey
	}
	groups := map[group][]contracts.LocalSequenceItem{}
	query = strings.ToLower(strings.TrimSpace(query))
	err := s.store.VisitLocalSequence(ctx, library, "", "", viewID, true, func(file storage.LocalSequenceFile) {
		k, item := parseSequence(file.Relative)
		if !k.episodes || !strings.Contains(strings.ToLower(k.title), query) {
			return
		}
		g := group{file.Library, file.Root, k}
		if len(groups[g]) > 2000 {
			return
		}
		item.ID = file.ID
		item.Position = file.Position
		item.Duration = file.Duration
		groups[g] = append(groups[g], item)
	})
	if err != nil {
		return nil, 0, err
	}
	series := []contracts.LocalSeries{}
	for g, items := range groups {
		if !orderSequence(items) {
			continue
		}
		row := contracts.LocalSeries{LibraryID: g.library, ID: items[0].ID, Title: g.key.title, Total: len(items)}
		for i, item := range items {
			if i == 0 || items[i-1].Season != item.Season {
				row.Seasons++
			}
			if item.Duration > 0 && item.Position >= item.Duration {
				row.Completed++
			} else if row.ResumeID == "" && item.Position > 0 {
				row.ResumeID = item.ID
			}
		}
		series = append(series, row)
	}
	slices.SortFunc(series, func(a, b contracts.LocalSeries) int {
		return cmp.Or(strings.Compare(a.Title, b.Title), strings.Compare(a.LibraryID, b.LibraryID), strings.Compare(a.ID, b.ID))
	})
	n := len(series)
	offset = min(offset, n)
	return series[offset : offset+min(limit, n-offset)], n, nil
}
