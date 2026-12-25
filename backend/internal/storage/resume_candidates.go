package storage

import (
	"context"

	"curated-backend/internal/library/moviecode"
)

// ResumeCandidate describes one unfinished file, or movie-level progress from a legacy client.
type ResumeCandidate struct {
	MovieID      string   `json:"movieId"`
	Title        string   `json:"title"`
	Code         string   `json:"code"`
	FileID       string   `json:"fileId,omitempty"`
	PartIndex    int      `json:"partIndex,omitempty"`
	PositionSec  float64  `json:"positionSec"`
	DurationSec  float64  `json:"durationSec"`
	RemainingSec *float64 `json:"remainingSec"`
	UpdatedAt    string   `json:"updatedAt"`
}

// ListResumeCandidates filters unfinished progress before paging. Zero minutes disables the time budget.
func (s *SQLiteStore) ListResumeCandidates(ctx context.Context, maxMinutes, limit, offset int) ([]ResumeCandidate, error) {
	rows, err := s.db.QueryContext(ctx, `WITH progress AS (
 SELECT f.movie_id,f.id file_id,f.part_index,f.location,p.position_sec,p.duration_sec,p.updated_at
 FROM movie_file_progress p JOIN movie_files f ON f.id=p.file_id WHERE f.trashed_at=''
 UNION ALL
 SELECT p.movie_id,p.file_id,coalesce(f.part_index,0),coalesce(f.location,''),p.position_sec,p.duration_sec,p.updated_at
 FROM playback_progress p LEFT JOIN movie_files f ON f.id=p.file_id AND f.movie_id=p.movie_id AND f.trashed_at=''
 WHERE (p.file_id='' OR f.id IS NOT NULL) AND NOT EXISTS(SELECT 1 FROM movie_file_progress fp WHERE fp.file_id=p.file_id)
 )
 SELECT m.id,coalesce(nullif(trim(m.user_title),''),m.title),m.code,p.file_id,p.part_index,p.location,p.position_sec,p.duration_sec,p.updated_at
 FROM progress p JOIN movies m ON m.id=p.movie_id WHERE `+sqlMovieActiveClause+`
 AND p.position_sec>=5 AND (p.duration_sec<=0 OR p.position_sec<p.duration_sec*0.95)
 AND (?=0 OR (p.duration_sec>0 AND p.duration_sec-p.position_sec<=?))
 ORDER BY julianday(p.updated_at) DESC,p.updated_at DESC,m.id,p.file_id LIMIT ? OFFSET ?`, maxMinutes, maxMinutes*60, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ResumeCandidate, 0, limit)
	for rows.Next() {
		var item ResumeCandidate
		var location string
		if err := rows.Scan(&item.MovieID, &item.Title, &item.Code, &item.FileID, &item.PartIndex, &location, &item.PositionSec, &item.DurationSec, &item.UpdatedAt); err != nil {
			return nil, err
		}
		if item.PartIndex == 0 {
			item.PartIndex = moviecode.ExtractPartIndex(location, item.Code)
		}
		if item.DurationSec > 0 {
			remaining := item.DurationSec - item.PositionSec
			item.RemainingSec = &remaining
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
