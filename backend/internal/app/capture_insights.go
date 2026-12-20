package app

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// A release's technical properties are not content genres.
var captureTechnical = regexp.MustCompile(`(?i)^(?:[0-9]{3,4}p|[248]k|[uf]?hd|sd|hdr10[+]?|hdr|dolby vision|[hx][.]?26[45]|hevc|av1|mp4|mkv|字幕|中文字幕|中字|subtitles?)$`)

func captureNames(names []string, actor bool) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range names {
		v = strings.TrimSpace(v)
		key := strings.ToLower(v)
		if actor {
			key = storage.NormalizeActorIdentity(v)
		}
		if key == "" || seen[key] || (!actor && captureTechnical.MatchString(v)) {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

type captureSummary struct {
	contracts.CaptureInsightRow
	days map[string]bool
}

func (r *captureSummary) add(m storage.CaptureMovie) {
	if m.Watched {
		r.Watched++
	}
	if m.Frames == 0 {
		return
	}
	r.Movies++
	r.Frames += m.Frames
	r.Positions += m.Positions
	if m.Watched {
		r.Covered++
	}
	if r.days == nil {
		r.days = map[string]bool{}
	}
	for day := range m.Days {
		r.days[day] = true
	}
	r.Days = len(r.days)
}

type captureGroups map[string]*captureSummary

func (groups captureGroups) add(names []string, actor bool, m storage.CaptureMovie) {
	for _, name := range captureNames(names, actor) {
		key := strings.ToLower(name)
		if actor {
			key = storage.NormalizeActorIdentity(name)
		}
		if groups[key] == nil {
			groups[key] = &captureSummary{}
			groups[key].Name = name
		}
		groups[key].add(m)
	}
}
func (groups captureGroups) rows() []contracts.CaptureInsightRow {
	out := []contracts.CaptureInsightRow{}
	for _, g := range groups {
		if g.Movies > 0 {
			out = append(out, g.CaptureInsightRow)
		}
	}
	return topCaptureRows(out)
}
func topCaptureRows(rows []contracts.CaptureInsightRow) []contracts.CaptureInsightRow {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Movies != b.Movies {
			return a.Movies > b.Movies
		}
		if a.Frames != b.Frames {
			return a.Frames > b.Frames
		}
		return a.Name < b.Name
	})
	return rows[:min(len(rows), personalInsightsMaxLimit)]
}
func summarizeCaptures(movies []storage.CaptureMovie) contracts.CaptureInsights {
	var total captureSummary
	actors, tags := captureGroups{}, captureGroups{}
	titles := []contracts.CaptureInsightRow{}
	for _, m := range movies {
		total.add(m)
		actors.add(m.Actors, true, m)
		tags.add(m.Tags, false, m)
		if m.Frames > 0 {
			var row captureSummary
			row.Name = m.Title
			row.add(m)
			titles = append(titles, row.CaptureInsightRow)
		}
	}
	return contracts.CaptureInsights{Total: total.CaptureInsightRow, Movies: topCaptureRows(titles), Actors: actors.rows(), Tags: tags.rows()}
}
func (a *App) GetCaptureInsights(ctx context.Context, period, timezone string) (contracts.CaptureInsights, error) {
	window, err := a.resolvePersonalInsightsWindow(ctx, period, timezone, personalInsightsNow())
	if err != nil {
		return contracts.CaptureInsights{}, err
	}
	zone, err := time.LoadLocation(window.timezone)
	if err != nil {
		return contracts.CaptureInsights{}, err
	}
	// Captures may predate the first recorded watch day.
	if window.rangeValue == contracts.PersonalInsightsRangeAll {
		window.from = "0001-01-01"
	}
	movies, err := a.store.CaptureMovies(ctx, window.from, window.to, zone)
	if err != nil {
		return contracts.CaptureInsights{}, err
	}
	out := summarizeCaptures(movies)
	out.Enabled, err = a.store.CaptureRecommendationsEnabled(ctx)
	return out, err
}
func (a *App) SetCaptureRecommendations(ctx context.Context, enabled bool) error {
	return a.store.SetCaptureRecommendations(ctx, enabled)
}
