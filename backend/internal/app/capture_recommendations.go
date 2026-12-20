package app

import (
	"context"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"math"
	"strings"
	"time"
)

// Each watched title contributes at most one unit per dimension, split across its credits.
type captureEvidence struct {
	watched, covered int
	strength         float64
}
type captureProfile struct {
	total    captureEvidence
	byEntity map[string]captureEvidence
	byMovie  map[string]map[string]captureEvidence
}

func (e captureEvidence) minus(other captureEvidence) captureEvidence {
	return captureEvidence{e.watched - other.watched, e.covered - other.covered, e.strength - other.strength}
}
func captureKey(kind, name string) string {
	if kind == "actor" {
		return "actor:" + storage.NormalizeActorIdentity(name)
	}
	return "tag:" + strings.ToLower(strings.TrimSpace(name))
}
func buildCaptureProfile(movies []storage.CaptureMovie) *captureProfile {
	p := &captureProfile{byEntity: map[string]captureEvidence{}, byMovie: map[string]map[string]captureEvidence{}}
	for _, m := range movies {
		if !m.Watched {
			continue
		}
		e := captureEvidence{watched: 1}
		if m.Positions > 0 && (m.Rating == 0 || m.Rating > 2) {
			e.covered = 1
			e.strength = math.Log1p(float64(min(m.Positions, 5))) / math.Log(6)
		}
		p.total.watched++
		p.total.covered += e.covered
		own := map[string]captureEvidence{"": e}
		p.byMovie[m.ID] = own
		add := func(kind string, names []string) {
			for _, name := range names {
				key := captureKey(kind, name)
				part := e
				part.strength /= float64(len(names))
				own[key] = part
				group := p.byEntity[key]
				group.watched++
				group.covered += part.covered
				group.strength += part.strength
				p.byEntity[key] = group
			}
		}
		add("actor", captureNames(m.Actors, true))
		add("tag", captureNames(m.Tags, false))
	}
	return p
}

// Use only the strongest match. A candidate never supplies its own evidence.
func (p *captureProfile) boost(m contracts.MovieListItemDTO) (float64, contracts.HomepageRecommendationReasonDTO) {
	var best contracts.HomepageRecommendationReasonDTO
	if p == nil || m.UserRating != nil && *m.UserRating <= 2 {
		return 0, best
	}
	own := p.byMovie[m.ID]
	total := p.total.minus(own[""])
	if total.watched < 4 {
		return 0, best
	}
	baseline := float64(total.covered) / float64(total.watched)
	score := 0.0
	match := func(kind string, names []string) {
		for _, name := range names {
			key := captureKey(kind, name)
			group := p.byEntity[key].minus(own[key])
			if group.covered < 3 {
				continue
			}
			// Smooth small samples towards the user's overall capture rate.
			lift := (float64(group.covered) - baseline*float64(group.watched)) / float64(group.watched+3)
			weight := 10 * lift * group.strength / float64(group.covered)
			if weight > score {
				score = weight
				best = contracts.HomepageRecommendationReasonDTO{Code: "capture_" + kind, EntityType: kind, EntityValue: name}
			}
		}
	}
	match("actor", captureNames(m.Actors, true))
	match("tag", captureNames(m.Tags, false))
	return score, best
}
func (a *App) dailyCaptureProfile(ctx context.Context, day string, enabled bool) (*captureProfile, error) {
	if !enabled {
		return nil, nil
	}
	end, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, err
	}
	movies, err := a.store.CaptureMovies(ctx, end.AddDate(0, 0, -89).Format(time.DateOnly), day, time.UTC)
	if err != nil {
		return nil, err
	}
	return buildCaptureProfile(movies), nil
}
func captureVersion(enabled bool) string {
	if enabled {
		return homepageDailyRecommendationGenerationVersion + "-captures"
	}
	return homepageDailyRecommendationGenerationVersion
}
