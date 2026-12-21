package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"curated-backend/internal/contracts"
)

// Translation writes and their checkpoints commit together. Source metadata is read-only.
type OrganizationTranslationInput struct {
	Manual                          bool
	MovieID, Kind, Source, Override string
	Available                       bool
	Revision                        int64
	Owner, CacheKey                 string
	Reused                          bool
}

func (s *SQLiteStore) NextOrganizationTranslation(ctx context.Context, id string) (OrganizationTranslationInput, error) {
	rows, err := s.PendingOrganizationTranslations(ctx, id, 1)
	if err != nil {
		return OrganizationTranslationInput{}, err
	}
	if len(rows) == 0 {
		return OrganizationTranslationInput{}, sql.ErrNoRows
	}
	return rows[0], nil
}

func (s *SQLiteStore) PendingOrganizationTranslations(ctx context.Context, id string, limit int) ([]OrganizationTranslationInput, error) {
	return s.translationInputs(ctx, `ai_organization_translations`, `t.job_id=? AND t.status='pending'`, id, limit)
}

func (s *SQLiteStore) PreviewTranslationInputs(ctx context.Context, ids []string) ([]OrganizationTranslationInput, error) {
	raw, _ := json.Marshal(ids)
	return s.translationInputs(ctx, `(SELECT DISTINCT value AS movie_id,kind FROM json_each(?) CROSS JOIN (SELECT 'title' kind UNION ALL SELECT 'summary'))`, `1`, string(raw), len(ids)*2)
}

func (s *SQLiteStore) translationInputs(ctx context.Context, source, filter, arg string, limit int) ([]OrganizationTranslationInput, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.movie_id,t.kind,COALESCE(CASE t.kind WHEN 'title' THEN m.title ELSE m.summary END,''),COALESCE(CASE t.kind WHEN 'title' THEN m.user_title ELSE m.user_summary END,''),m.id IS NOT NULL AND (m.trashed_at IS NULL OR TRIM(m.trashed_at)='') ,COALESCE(o.revision,0),COALESCE(o.source_kind,''), COALESCE(o.source_kind!='ai_translation' AND o.protected=1,0) FROM `+source+` t LEFT JOIN movies m ON m.id=t.movie_id LEFT JOIN movie_field_ownership o ON o.movie_id=m.id AND o.field_name=t.kind WHERE `+filter+` ORDER BY t.kind,t.movie_id LIMIT ?`, arg, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OrganizationTranslationInput
	for rows.Next() {
		var v OrganizationTranslationInput
		if err = rows.Scan(&v.MovieID, &v.Kind, &v.Source, &v.Override, &v.Available, &v.Revision, &v.Owner, &v.Manual); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CompleteOrganizationTranslation(ctx context.Context, id string, v OrganizationTranslationInput, proposed, status, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var active int
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_organization_translations t JOIN ai_tag_organization_jobs j ON j.id=t.job_id WHERE j.id=? AND j.status='running' AND j.deleted_at='' AND t.movie_id=? AND t.kind=? AND t.status='pending'`, id, v.MovieID, v.Kind).Scan(&active)
	if err != nil {
		return err
	}
	if active != 1 {
		return ErrAIWriteConflict
	}
	if status == "succeeded" {
		column := "title"
		if v.Kind == "summary" {
			column = "summary"
		} else if v.Kind != "title" {
			return ErrAIWriteConflict
		}
		var current int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM movies m WHERE id=? AND `+column+`=? AND COALESCE(user_`+column+`,'')=? AND COALESCE((SELECT revision FROM movie_field_ownership WHERE movie_id=m.id AND field_name=?),0)=? AND `+sqlMovieActiveClause, v.MovieID, v.Source, v.Override, column, v.Revision).Scan(&current); err != nil {
			return err
		}
		if current != 1 {
			status, reason = "conflict", "TRANSLATION_SOURCE_CHANGED"
			v.Reused = false
		} else {
			revision := v.Revision
			if !v.Reused || proposed != v.Override || v.Owner != "ai_translation" {
				if _, err = tx.ExecContext(ctx, `UPDATE movies SET user_`+column+`=?,updated_at=? WHERE id=?`, proposed, nowUTC(), v.MovieID); err != nil {
					return err
				}
				_, owner, e := bumpFieldOwnershipTx(ctx, tx, v.MovieID, column, "ai_translation", "", true, false, nowUTC())
				if e != nil {
					return e
				}
				revision = owner.Revision
			}
			if v.CacheKey != "" {
				_, err = tx.ExecContext(ctx, `INSERT INTO movie_translation_cache(movie_id,kind,cache_key,revision,output_digest) VALUES(?,?,?,?,?) ON CONFLICT(movie_id,kind) DO UPDATE SET cache_key=excluded.cache_key,revision=excluded.revision,output_digest=excluded.output_digest`, v.MovieID, v.Kind, v.CacheKey, revision, translationDigest(proposed))
				if err != nil {
					return err
				}
			}
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE ai_organization_translations SET status=?,reason=?,reused=? WHERE job_id=? AND movie_id=? AND kind=?`, status, reason, v.Reused, id, v.MovieID, v.Kind); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE ai_tag_organization_jobs SET revision=revision+1,updated_at=? WHERE id=?`, nowUTC(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) organizationCounts(ctx context.Context, j *contracts.TagOrganizationJobDTO) error {
	// Aggregate by movie, so multiple selected actions never inflate movie counts.
	tags := slices.Contains(j.Tasks, "tags")
	return s.db.QueryRowContext(ctx, `WITH results AS (
 SELECT i.movie_id,
 (? AND i.status='pending') OR EXISTS(SELECT 1 FROM ai_organization_translations t WHERE t.job_id=i.job_id AND t.movie_id=i.movie_id AND t.status='pending') pending,
 (? AND i.status IN ('failed','conflict')) OR EXISTS(SELECT 1 FROM ai_organization_translations t WHERE t.job_id=i.job_id AND t.movie_id=i.movie_id AND t.status IN ('failed','conflict')) failed,
 (? AND i.status='unresolved') unresolved,
 NOT EXISTS(SELECT 1 FROM ai_organization_translations t WHERE t.job_id=i.job_id AND t.movie_id=i.movie_id AND t.status='pending') translated
 FROM ai_tag_organization_items i WHERE i.job_id=?)
 SELECT COUNT(*),COALESCE(SUM(NOT pending),0),COALESCE(SUM(NOT pending AND NOT failed AND NOT unresolved),0),COALESCE(SUM(NOT pending AND NOT failed AND unresolved),0),COALESCE(SUM(NOT pending AND failed),0),COALESCE(SUM(translated),0),(SELECT COUNT(*) FROM ai_organization_translations WHERE job_id=? AND reused=1) FROM results`, tags, tags, tags, j.ID, j.ID).Scan(&j.Total, &j.Processed, &j.Succeeded, &j.Unresolved, &j.Failed, &j.TranslationProcessed, &j.ReusedTranslations)
}

func (s *SQLiteStore) mergeOrganizationTranslations(ctx context.Context, id string, tasks []string, v *contracts.TagOrganizationItemDTO) error {
	rows, err := s.db.QueryContext(ctx, `SELECT kind,status,reason FROM ai_organization_translations WHERE job_id=? AND movie_id=? ORDER BY kind`, id, v.MovieID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	pending, failed := false, false
	if !slices.Contains(tasks, "tags") {
		v.Status = "succeeded"
		v.Reason = ""
	}
	for rows.Next() {
		var r contracts.OrganizationTranslationDTO
		if err = rows.Scan(&r.Kind, &r.Status, &r.Reason); err != nil {
			return err
		}
		v.Translations = append(v.Translations, r)
		pending = pending || r.Status == "pending"
		if r.Status == "failed" || r.Status == "conflict" {
			failed = true
			v.Reason = r.Reason
		}
	}
	if pending || v.Status == "pending" {
		v.Status = "pending"
	} else if failed {
		v.Status = "failed"
	}
	return rows.Err()
}
