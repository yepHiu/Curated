package storage

import (
	"context"
	"database/sql"
	"encoding/json"
)

// With ids supplied, preview only those movies. Otherwise use the pending job
// snapshot. The same checks run again in the transaction that commits reuse.
func topicHits(ctx context.Context, tx *sql.Tx, jobID, key string, ids []string) (map[string]bool, error) {
	hits := map[string]bool{}
	if key == "" {
		return hits, nil
	}
	scope := `SELECT movie_id FROM ai_tag_organization_items WHERE job_id=? AND status='pending'`
	arg := jobID
	if ids != nil {
		scope = `SELECT value FROM json_each(?)`
		raw, _ := json.Marshal(ids)
		arg = string(raw)
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.title,m.summary,a.input_fingerprint,
 (SELECT json_group_array(name) FROM (SELECT t.name FROM tags t JOIN movie_tags mt ON mt.tag_id=t.id WHERE mt.movie_id=m.id AND t.type='nfo' ORDER BY t.name))
 FROM movies m JOIN movie_topic_analysis a ON a.movie_id=m.id LEFT JOIN movie_tag_revisions r ON r.movie_id=m.id
 WHERE m.id IN (`+scope+`) AND a.analysis_key=? AND a.tag_revision=COALESCE(r.revision,0)
 AND NOT EXISTS(SELECT 1 FROM movie_topic_issues q WHERE q.movie_id=m.id) AND `+sqlMovieActiveClause, arg, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title, summary, fingerprint, raw string
		if err = rows.Scan(&id, &title, &summary, &fingerprint, &raw); err != nil {
			return nil, err
		}
		var tags []string
		if err = json.Unmarshal([]byte(raw), &tags); err != nil {
			return nil, err
		}
		if topicInputFingerprint(title, summary, tags) == fingerprint {
			hits[id] = true
		}
	}
	return hits, rows.Err()
}

func (s *SQLiteStore) TopicCacheHits(ctx context.Context, jobID, key string, ids []string) (map[string]bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return topicHits(ctx, tx, jobID, key, ids)
}

// A hit only completes this job's checkpoint. Keep the original analysis owner
// so undo, issues and manual exclusions retain their original semantics.
func (s *SQLiteStore) PrepareTopicClassification(ctx context.Context, jobID, key string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var force bool
	if err = tx.QueryRowContext(ctx, `UPDATE ai_tag_organization_jobs SET analysis_key=? WHERE id=? AND status='running' AND deleted_at='' RETURNING force_refresh`, key, jobID).Scan(&force); err != nil {
		return err
	}
	if !force {
		hits, err := topicHits(ctx, tx, jobID, key, nil)
		if err != nil {
			return err
		}
		for id := range hits {
			_, err = tx.ExecContext(ctx, `UPDATE ai_tag_organization_items SET reused=1,
 (status,reason,input_fingerprint,evidence_json)=(SELECT a.outcome,i.reason,a.input_fingerprint,i.evidence_json FROM movie_topic_analysis a JOIN ai_tag_organization_items i ON i.job_id=a.job_id AND i.movie_id=a.movie_id WHERE a.movie_id=?)
 WHERE job_id=? AND movie_id=? AND status='pending'`, id, jobID, id)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
