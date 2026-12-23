package storage

import (
	"context"
	"database/sql"
)

// MetadataGap identifies missing catalog fields without reading media files.
type MetadataGap struct {
	MovieID string   `json:"movieId"`
	Title   string   `json:"title"`
	Code    string   `json:"code"`
	Missing []string `json:"missing"`
}

// ListMetadataGaps counts and pages active movies from the same database snapshot.
// Supported field values: all, cover, summary, actors, tags, director, rating.
func (s *SQLiteStore) ListMetadataGaps(ctx context.Context, field string, limit, offset int) ([]MetadataGap, int, error) {
	// The local poster check follows library health's registered cover/poster/thumb rule.
	const catalog = `WITH catalog AS (
		SELECT
			m.id,
			coalesce(nullif(trim(m.user_title),''),m.title) title,
			m.code,
			trim(m.cover_url)='' AND NOT EXISTS(SELECT 1 FROM media_assets a WHERE a.movie_id=m.id AND trim(a.local_path)!=''
				AND (a.type LIKE '%cover%' OR a.type LIKE '%poster%' OR a.type LIKE '%thumb%')) AS no_cover,
			lower(trim(coalesce(nullif(trim(m.user_summary),''),m.summary))) IN ('','metadata pending scrape.') AS no_summary,
			NOT EXISTS(SELECT 1 FROM movie_actors ma WHERE ma.movie_id=m.id) AS no_actors,
			NOT EXISTS(SELECT 1 FROM movie_tags mt INNER JOIN tags t ON t.id=mt.tag_id WHERE mt.movie_id=m.id AND t.type='nfo') AS no_tags,
			trim(coalesce(m.director,''))='' AS no_director,
			m.user_rating IS NULL AS no_rating
		FROM movies m WHERE ` + sqlMovieActiveClause + `
	) `
	filter := "no_cover OR no_summary"
	switch field {
	case "cover":
		filter = "no_cover"
	case "summary":
		filter = "no_summary"
	case "actors":
		filter = "no_actors"
	case "tags":
		filter = "no_tags"
	case "director":
		filter = "no_director"
	case "rating":
		filter = "no_rating"
	case "any":
		filter = "no_cover OR no_summary OR no_actors OR no_tags OR no_director OR no_rating"
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	var total int
	if err := tx.QueryRowContext(ctx, catalog+"SELECT count(*) FROM catalog WHERE "+filter).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, catalog+"SELECT id,title,code,no_cover,no_summary,no_actors,no_tags,no_director,no_rating FROM catalog WHERE "+filter+" ORDER BY id LIMIT ? OFFSET ?", limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]MetadataGap, 0, limit)
	for rows.Next() {
		var item MetadataGap
		var cover, summary, actors, tags, director, rating bool
		if err := rows.Scan(&item.MovieID, &item.Title, &item.Code, &cover, &summary, &actors, &tags, &director, &rating); err != nil {
			return nil, 0, err
		}
		if cover {
			item.Missing = append(item.Missing, "cover")
		}
		if summary {
			item.Missing = append(item.Missing, "summary")
		}
		if field == "any" || field == "actors" {
			if actors {
				item.Missing = append(item.Missing, "actors")
			}
		}
		if field == "any" || field == "tags" {
			if tags {
				item.Missing = append(item.Missing, "tags")
			}
		}
		if field == "any" || field == "director" {
			if director {
				item.Missing = append(item.Missing, "director")
			}
		}
		if field == "any" || field == "rating" {
			if rating {
				item.Missing = append(item.Missing, "rating")
			}
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}
