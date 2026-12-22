package storage

import (
	"context"
	"database/sql"
	"sort"
	"strings"

	"curated-backend/internal/contracts"
)

// FacetCount is one named bucket in a library facet distribution.
type FacetCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// LibraryFacets summarizes distributions across movies matching a filter request.
type LibraryFacets struct {
	TotalMovies     int          `json:"totalMovies"`
	FavoriteCount   int          `json:"favoriteCount"`
	FC2Count        int          `json:"fc2Count"`
	UnwatchedCount  int          `json:"unwatchedCount"`
	InProgressCount int          `json:"inProgressCount"`
	CompletedCount  int          `json:"completedCount"`
	RatedCount      int          `json:"ratedCount"`
	UnratedCount    int          `json:"unratedCount"`
	TopMetadataTags []FacetCount `json:"topMetadataTags"`
	TopUserTags     []FacetCount `json:"topUserTags"`
	TopStudios      []FacetCount `json:"topStudios"`
	Years           []FacetCount `json:"years"`
	Resolutions     []FacetCount `json:"resolutions"`
}

// RelatedMovie describes one similar movie and the shared signals explaining the match.
type RelatedMovie struct {
	Movie        contracts.MovieListItemDTO `json:"movie"`
	Score        int                        `json:"score"`
	SameStudio   bool                       `json:"sameStudio,omitempty"`
	SharedActors []string                   `json:"sharedActors,omitempty"`
	SharedTags   []string                   `json:"sharedTags,omitempty"`
}

// ActorCollaborations summarizes frequent co-stars, studios, and tags for one actor.
type ActorCollaborations struct {
	ActorName   string       `json:"actorName"`
	MovieCount  int          `json:"movieCount"`
	CoActors    []FacetCount `json:"coActors"`
	TopStudios  []FacetCount `json:"topStudios"`
	TopTags     []FacetCount `json:"topTags"`
	TopUserTags []FacetCount `json:"topUserTags"`
}

// GetLibraryFacets aggregates counts and top facet buckets in a single read-only snapshot.
func (s *SQLiteStore) GetLibraryFacets(ctx context.Context, req contracts.ListMoviesRequest, topLimit int) (LibraryFacets, error) {
	if topLimit <= 0 {
		topLimit = 30
	}
	if topLimit > 100 {
		topLimit = 100
	}
	whereClause, args := buildMovieFilters(req)
	out := LibraryFacets{
		TopMetadataTags: []FacetCount{},
		TopUserTags:     []FacetCount{},
		TopStudios:      []FacetCount{},
		Years:           []FacetCount{},
		Resolutions:     []FacetCount{},
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()

	summarySQL := `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN m.is_favorite = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN UPPER(TRIM(m.code)) LIKE 'FC2%' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN m.user_rating IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN m.user_rating IS NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN NOT EXISTS (SELECT 1 FROM library_played_movies p WHERE p.movie_id = m.id)
				AND NOT EXISTS (SELECT 1 FROM playback_progress pp WHERE pp.movie_id = m.id AND pp.position_sec >= 5)
				THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN EXISTS (SELECT 1 FROM playback_progress pp WHERE pp.movie_id = m.id AND pp.position_sec >= 5
				AND (pp.duration_sec <= 0 OR pp.position_sec < pp.duration_sec * 0.95))
				THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN EXISTS (SELECT 1 FROM playback_progress pp WHERE pp.movie_id = m.id AND pp.duration_sec > 0
				AND pp.position_sec >= pp.duration_sec * 0.95)
				THEN 1 ELSE 0 END), 0)
		FROM movies m ` + whereClause
	if err := tx.QueryRowContext(ctx, summarySQL, args...).Scan(
		&out.TotalMovies,
		&out.FavoriteCount,
		&out.FC2Count,
		&out.RatedCount,
		&out.UnratedCount,
		&out.UnwatchedCount,
		&out.InProgressCount,
		&out.CompletedCount,
	); err != nil {
		return out, err
	}

	tagQuery := func(tagType string) ([]FacetCount, error) {
		qArgs := append(append([]any{}, args...), tagType, topLimit)
		rows, err := tx.QueryContext(ctx, `
			SELECT t.name, COUNT(DISTINCT m.id) AS cnt
			FROM movies m
			INNER JOIN movie_tags mt ON mt.movie_id = m.id
			INNER JOIN tags t ON t.id = mt.tag_id
			`+whereClause+` AND t.type = ?
			GROUP BY t.name
			ORDER BY cnt DESC, t.name ASC
			LIMIT ?`, qArgs...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanFacetCounts(rows)
	}
	if out.TopMetadataTags, err = tagQuery("nfo"); err != nil {
		return out, err
	}
	if out.TopUserTags, err = tagQuery("user"); err != nil {
		return out, err
	}

	studioArgs := append(append([]any{}, args...), topLimit)
	if rows, err := tx.QueryContext(ctx, `
		SELECT TRIM(COALESCE(NULLIF(TRIM(m.user_studio), ''), m.studio)) AS val, COUNT(*) AS cnt
		FROM movies m
		`+whereClause+` AND TRIM(COALESCE(NULLIF(TRIM(m.user_studio), ''), m.studio)) != ''
		GROUP BY val
		ORDER BY cnt DESC, val ASC
		LIMIT ?`, studioArgs...); err != nil {
		return out, err
	} else {
		defer rows.Close()
		if out.TopStudios, err = scanFacetCounts(rows); err != nil {
			return out, err
		}
	}

	yearArgs := append(append([]any{}, args...), topLimit)
	if rows, err := tx.QueryContext(ctx, `
		SELECT CASE WHEN (`+sqlMovieEffectiveYear+`) BETWEEN 1800 AND 3000
			THEN CAST((`+sqlMovieEffectiveYear+`) AS TEXT) ELSE 'unknown' END AS val, COUNT(*) AS cnt
		FROM movies m
		`+whereClause+`
		GROUP BY val
		ORDER BY CASE WHEN val = 'unknown' THEN 1 ELSE 0 END ASC, val DESC
		LIMIT ?`, yearArgs...); err != nil {
		return out, err
	} else {
		defer rows.Close()
		if out.Years, err = scanFacetCounts(rows); err != nil {
			return out, err
		}
	}

	resArgs := append(append([]any{}, args...), topLimit)
	if rows, err := tx.QueryContext(ctx, `
		SELECT COALESCE(NULLIF(TRIM(m.resolution), ''), 'unknown') AS val, COUNT(*) AS cnt
		FROM movies m
		`+whereClause+`
		GROUP BY val
		ORDER BY cnt DESC, val ASC
		LIMIT ?`, resArgs...); err != nil {
		return out, err
	} else {
		defer rows.Close()
		if out.Resolutions, err = scanFacetCounts(rows); err != nil {
			return out, err
		}
	}

	return out, nil
}

// GetRelatedMovies ranks active movies sharing actors (weight 4), studio (weight 2), or tags (weight 1).
func (s *SQLiteStore) GetRelatedMovies(ctx context.Context, movieID string, limit int) ([]RelatedMovie, error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > 30 {
		limit = 30
	}
	target, err := s.GetMovieDetail(ctx, movieID)
	if err != nil {
		return nil, err
	}
	actorSet := map[string]bool{}
	for _, a := range target.Actors {
		actorSet[strings.ToLower(strings.TrimSpace(a))] = true
	}
	tagSet := map[string]bool{}
	for _, t := range append(append([]string{}, target.Tags...), target.UserTags...) {
		tagSet[strings.ToLower(strings.TrimSpace(t))] = true
	}
	studio := strings.ToLower(strings.TrimSpace(target.Studio))

	// Gather up to 200 candidate IDs sharing at least one actor, studio, or tag.
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id,
			(CASE WHEN ? != '' AND LOWER(TRIM(COALESCE(NULLIF(TRIM(m.user_studio), ''), m.studio))) = ? THEN 2 ELSE 0 END) +
			(SELECT COUNT(*) * 4 FROM movie_actors ma1
				INNER JOIN movie_actors ma2 ON ma2.actor_id = ma1.actor_id
				WHERE ma1.movie_id = m.id AND ma2.movie_id = ?) +
			(SELECT COUNT(*) FROM movie_tags mt1
				INNER JOIN movie_tags mt2 ON mt2.tag_id = mt1.tag_id
				WHERE mt1.movie_id = m.id AND mt2.movie_id = ?) AS score
		FROM movies m
		WHERE `+sqlMovieActiveClause+` AND m.id != ?
		ORDER BY score DESC, m.added_at DESC
		LIMIT ?`, studio, studio, movieID, movieID, movieID, limit*2)
	if err != nil {
		return nil, err
	}
	type scoredID struct {
		id    string
		score int
	}
	var candidates []scoredID
	var ids []string
	for rows.Next() {
		var c scoredID
		if err := rows.Scan(&c.id, &c.score); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if c.score <= 0 {
			continue
		}
		candidates = append(candidates, c)
		ids = append(ids, c.id)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []RelatedMovie{}, nil
	}
	page, err := s.ListMovies(ctx, contracts.ListMoviesRequest{MovieIDs: ids, Limit: len(ids)})
	if err != nil {
		return nil, err
	}
	byID := map[string]contracts.MovieListItemDTO{}
	for _, item := range page.Items {
		byID[item.ID] = item
	}
	out := make([]RelatedMovie, 0, min(limit, len(candidates)))
	for _, c := range candidates {
		item, ok := byID[c.id]
		if !ok {
			continue
		}
		rel := RelatedMovie{
			Movie:      item,
			Score:      c.score,
			SameStudio: studio != "" && strings.ToLower(strings.TrimSpace(item.Studio)) == studio,
		}
		for _, a := range item.Actors {
			if actorSet[strings.ToLower(strings.TrimSpace(a))] {
				rel.SharedActors = append(rel.SharedActors, a)
			}
		}
		seenTag := map[string]bool{}
		for _, t := range append(append([]string{}, item.Tags...), item.UserTags...) {
			k := strings.ToLower(strings.TrimSpace(t))
			if tagSet[k] && !seenTag[k] {
				seenTag[k] = true
				rel.SharedTags = append(rel.SharedTags, t)
			}
		}
		out = append(out, rel)
		if len(out) >= limit {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out, nil
}

// GetActorCollaborations computes frequent co-stars, studios, and tags for one actor.
func (s *SQLiteStore) GetActorCollaborations(ctx context.Context, actorName string, limit int) (ActorCollaborations, error) {
	if limit <= 0 {
		limit = 15
	}
	if limit > 50 {
		limit = 50
	}
	profile, err := s.GetActorProfile(ctx, actorName)
	if err != nil {
		return ActorCollaborations{}, err
	}
	canonical := profile.Name
	out := ActorCollaborations{
		ActorName:   canonical,
		CoActors:    []FacetCount{},
		TopStudios:  []FacetCount{},
		TopTags:     []FacetCount{},
		TopUserTags: []FacetCount{},
	}

	const movieCTE = `
		WITH target_movies AS (
			SELECT DISTINCT m.id, TRIM(COALESCE(NULLIF(TRIM(m.user_studio), ''), m.studio)) AS studio
			FROM movies m
			INNER JOIN movie_actors ma ON ma.movie_id = m.id
			INNER JOIN actors a ON a.id = ma.actor_id
			WHERE ` + sqlMovieActiveClause + ` AND a.name = ?
		) `

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.QueryRowContext(ctx, movieCTE+`SELECT COUNT(*) FROM target_movies`, canonical).Scan(&out.MovieCount); err != nil {
		return out, err
	}
	if rows, err := tx.QueryContext(ctx, movieCTE+`
		SELECT a.name, COUNT(DISTINCT tm.id) AS cnt
		FROM target_movies tm
		INNER JOIN movie_actors ma ON ma.movie_id = tm.id
		INNER JOIN actors a ON a.id = ma.actor_id
		WHERE a.name != ?
		GROUP BY a.name
		ORDER BY cnt DESC, a.name ASC
		LIMIT ?`, canonical, canonical, limit); err != nil {
		return out, err
	} else {
		defer rows.Close()
		if out.CoActors, err = scanFacetCounts(rows); err != nil {
			return out, err
		}
	}
	if rows, err := tx.QueryContext(ctx, movieCTE+`
		SELECT studio, COUNT(*) AS cnt
		FROM target_movies
		WHERE studio != ''
		GROUP BY studio
		ORDER BY cnt DESC, studio ASC
		LIMIT ?`, canonical, limit); err != nil {
		return out, err
	} else {
		defer rows.Close()
		if out.TopStudios, err = scanFacetCounts(rows); err != nil {
			return out, err
		}
	}
	tagQuery := func(tagType string) ([]FacetCount, error) {
		rows, err := tx.QueryContext(ctx, movieCTE+`
			SELECT t.name, COUNT(DISTINCT tm.id) AS cnt
			FROM target_movies tm
			INNER JOIN movie_tags mt ON mt.movie_id = tm.id
			INNER JOIN tags t ON t.id = mt.tag_id
			WHERE t.type = ?
			GROUP BY t.name
			ORDER BY cnt DESC, t.name ASC
			LIMIT ?`, canonical, tagType, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanFacetCounts(rows)
	}
	if out.TopTags, err = tagQuery("nfo"); err != nil {
		return out, err
	}
	if out.TopUserTags, err = tagQuery("user"); err != nil {
		return out, err
	}
	return out, nil
}

func scanFacetCounts(rows *sql.Rows) ([]FacetCount, error) {
	out := []FacetCount{}
	for rows.Next() {
		var row FacetCount
		if err := rows.Scan(&row.Name, &row.Count); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
