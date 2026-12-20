package storage

import (
	"context"
	"encoding/json"
	"time"
)

// CaptureMovie contains no media, file paths or frame identifiers.
type CaptureMovie struct {
	ID, Title         string
	Actors, Tags      []string
	Watched           bool
	Rating            float64
	Frames, Positions int
	Days              map[string]bool
}

// CaptureMovies streams time-sorted metadata, keeping one summary per title.
// Include watched titles without captures so coverage has an independent denominator.
func (s *SQLiteStore) CaptureMovies(ctx context.Context, from, to string, zone *time.Location) ([]CaptureMovie, error) {
	start, err := time.ParseInLocation(time.DateOnly, from, zone)
	if err != nil {
		return nil, err
	}
	end, err := time.ParseInLocation(time.DateOnly, to, zone)
	if err != nil {
		return nil, err
	}
	end = end.AddDate(0, 0, 1)
	// Widen the indexed date filter to accommodate timestamps with explicit offsets.
	lower, upper := start.UTC().AddDate(0, 0, -1).Format(time.DateOnly), end.UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `WITH watched AS (
 SELECT DISTINCT movie_id FROM playback_daily_watch_time WHERE day_key BETWEEN ? AND ? AND watched_sec>0
 ), relevant AS (SELECT movie_id FROM watched UNION SELECT movie_id FROM curated_frames WHERE captured_at>=? AND captured_at<?)
 SELECT m.id,COALESCE(NULLIF(TRIM(m.title),''),m.code),w.movie_id IS NOT NULL,COALESCE(m.user_rating,0),
 (SELECT json_group_array(a.name) FROM movie_actors ma JOIN actors a ON a.id=ma.actor_id WHERE ma.movie_id=m.id),
 (SELECT json_group_array(t.name) FROM movie_tags mt JOIN tags t ON t.id=mt.tag_id WHERE mt.movie_id=m.id AND t.type='nfo')
 FROM relevant r JOIN movies m ON m.id=r.movie_id LEFT JOIN watched w ON w.movie_id=m.id
 WHERE COALESCE(m.trashed_at,'')='' ORDER BY m.id`, from, to, lower, upper)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var movies []CaptureMovie
	index := map[string]int{}
	for rows.Next() {
		var m CaptureMovie
		var actors, tags string
		if err := rows.Scan(&m.ID, &m.Title, &m.Watched, &m.Rating, &actors, &tags); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(actors), &m.Actors); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(tags), &m.Tags); err != nil {
			return nil, err
		}
		index[m.ID] = len(movies)
		movies = append(movies, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	captures, err := tx.QueryContext(ctx, `SELECT movie_id,file_id,position_sec,captured_at FROM curated_frames
 WHERE captured_at>=? AND captured_at<? ORDER BY movie_id,file_id,position_sec`, lower, upper)
	if err != nil {
		return nil, err
	}
	defer captures.Close()
	var lastMovie, lastFile string
	var anchor float64
	for captures.Next() {
		var id, file, stamp string
		var pos float64
		if err := captures.Scan(&id, &file, &pos, &stamp); err != nil {
			return nil, err
		}
		i, ok := index[id]
		if !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil || at.Before(start) || !at.Before(end) {
			continue
		}
		m := &movies[i]
		if m.Days == nil {
			m.Days = map[string]bool{}
		}
		m.Days[at.In(zone).Format(time.DateOnly)] = true
		m.Frames++
		if id != lastMovie || file != lastFile || pos-anchor >= 10 {
			m.Positions++
			lastMovie, lastFile, anchor = id, file, pos
		}
	}
	return movies, captures.Err()
}

func (s *SQLiteStore) CaptureRecommendationsEnabled(ctx context.Context) (bool, error) {
	var enabled bool
	err := s.db.QueryRowContext(ctx, "SELECT enabled FROM capture_preferences WHERE id=1").Scan(&enabled)
	return enabled, err
}
func (s *SQLiteStore) SetCaptureRecommendations(ctx context.Context, enabled bool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE capture_preferences SET enabled=? WHERE id=1", enabled)
	return err
}
