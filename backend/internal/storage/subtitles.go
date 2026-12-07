package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"encoding/json"
)

// SubtitleRecord persists metadata only. Body checkpoints are separate files.
type SubtitleRecord struct {
	Job           contracts.SubtitleJob `json:"job"`
	AttemptID     string                `json:"attemptId,omitempty"`
	RequestID     string                `json:"requestId"`
	SourcePath    string                `json:"sourcePath"`
	Revision      string                `json:"revision"`
	AudioTrack    int                   `json:"audioTrack"`
	TextBaseURL   string                `json:"textBaseUrl"`
	TextModel     string                `json:"textModel"`
	PromptVersion string                `json:"promptVersion"`
}

// SubtitleTranslationUsage uses billed calls from the same model and prompt.
// Small prompts are dominated by the fixed instructions and give noisy ratios.
func (s *SQLiteStore) SubtitleTranslationUsage(ctx context.Context, r SubtitleRecord) (ratio float64, truncatedAt int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(1.0 * completion_tokens / prompt_tokens), 0),
		COALESCE(MIN(CASE WHEN error_code='output_truncated' THEN completion_tokens END), 0)
		FROM (SELECT a.prompt_tokens, a.completion_tokens, a.error_code
		      FROM ai_runs a JOIN subtitle_jobs j ON j.id=a.action
		      WHERE a.channel='subtitle' AND a.model=? AND a.prompt_version=? AND a.provider=?
		        AND json_extract(j.payload, '$.textBaseUrl')=?
		        AND a.prompt_tokens>=512 AND a.completion_tokens>0
		        AND (a.status='completed' OR a.error_code='output_truncated')
		      ORDER BY a.started_at DESC LIMIT 12)`, r.TextModel, r.PromptVersion, r.Job.TranslationModel, r.TextBaseURL).Scan(&ratio, &truncatedAt)
	return
}

func (s *SQLiteStore) ListSubtitleRecords(ctx context.Context, movieID string) ([]SubtitleRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT payload FROM subtitle_jobs WHERE (?='' OR movie_id=?) ORDER BY updated_at DESC`, movieID, movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []SubtitleRecord{}
	for rows.Next() {
		var raw string
		var r SubtitleRecord
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &r); err != nil {
			return nil, err
		}
		r.Job.AudioTrack = r.AudioTrack // Existing jobs stored the track outside the public DTO.
		result = append(result, r)
	}
	return result, rows.Err()
}
func (s *SQLiteStore) SubtitleRecord(ctx context.Context, id string) (SubtitleRecord, error) {
	var raw string
	var r SubtitleRecord
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM subtitle_jobs WHERE id=?`, id).Scan(&raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &r)
		r.Job.AudioTrack = r.AudioTrack
	}
	return r, err
}
func (s *SQLiteStore) SaveSubtitleRecord(ctx context.Context, r SubtitleRecord) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO subtitle_jobs(id,request_id,movie_id,file_id,state,payload,updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET state=excluded.state,payload=excluded.payload,updated_at=excluded.updated_at`, r.Job.ID, r.RequestID, r.Job.MovieID, r.Job.FileID, r.Job.State, string(raw), r.Job.UpdatedAt)
	return err
}
