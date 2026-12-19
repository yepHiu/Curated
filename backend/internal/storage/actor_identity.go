package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"curated-backend/internal/contracts"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type actorIdentityQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type resolvedActorIdentity struct {
	ID       int64
	Name     string
	WasAlias bool
}

// NormalizeActorIdentity applies the one canonical comparison form used by
// actor names, aliases, merge previews, and metadata ingestion.
func NormalizeActorIdentity(value string) string {
	value = norm.NFKC.String(strings.TrimSpace(value))
	value = strings.Join(strings.Fields(value), " ")
	return cases.Fold().String(value)
}

func resolveActorIdentity(ctx context.Context, q actorIdentityQueryer, rawName string) (resolvedActorIdentity, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return resolvedActorIdentity{}, contracts.ErrActorNotFound
	}

	var out resolvedActorIdentity
	err := q.QueryRowContext(ctx, `SELECT id, name FROM actors WHERE name = ?`, name).Scan(&out.ID, &out.Name)
	switch {
	case err == nil:
		return out, nil
	case !errors.Is(err, sql.ErrNoRows):
		return resolvedActorIdentity{}, err
	}

	normalized := NormalizeActorIdentity(name)
	if normalized == "" {
		return resolvedActorIdentity{}, contracts.ErrActorNotFound
	}
	err = q.QueryRowContext(ctx, `
		SELECT a.id, a.name
		FROM actor_aliases aa
		JOIN actors a ON a.id = aa.canonical_actor_id
		WHERE aa.normalized_alias = ?`, normalized,
	).Scan(&out.ID, &out.Name)
	switch {
	case err == nil:
		out.WasAlias = true
		return out, nil
	case !errors.Is(err, sql.ErrNoRows):
		return resolvedActorIdentity{}, err
	}

	// Existing libraries can contain multiple pre-merge names that normalize to
	// the same identity. Resolve deterministically to prevent creating a third
	// fragment; the merge workbench remains the explicit way to consolidate them.
	err = q.QueryRowContext(ctx, `
		SELECT id, name
		FROM actors
		WHERE normalized_name = ?
		ORDER BY id ASC
		LIMIT 1`, normalized,
	).Scan(&out.ID, &out.Name)
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, sql.ErrNoRows):
		return resolvedActorIdentity{}, contracts.ErrActorNotFound
	default:
		return resolvedActorIdentity{}, err
	}
}

// ResolveActorCanonicalName returns the canonical display name for either a
// canonical name or any persisted alias.
func (s *SQLiteStore) ResolveActorCanonicalName(ctx context.Context, rawName string) (string, error) {
	identity, err := resolveActorIdentity(ctx, s.db, rawName)
	if err != nil {
		return "", err
	}
	return identity.Name, nil
}

// backfillActorNormalizedNames 仅在未统计更新条数的调用路径中回填演员规范化名称。
func backfillActorNormalizedNames(ctx context.Context, tx *sql.Tx) error {
	_, err := backfillActorNormalizedNamesCount(ctx, tx)
	return err
}

// backfillActorNormalizedNamesCount 在给定事务中回填演员规范化名称并返回更新行数。
func backfillActorNormalizedNamesCount(ctx context.Context, tx *sql.Tx) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, COALESCE(normalized_name, '') FROM actors ORDER BY id`)
	if err != nil {
		return 0, err
	}
	type actorNameUpdate struct {
		id         int64
		normalized string
	}
	updates := make([]actorNameUpdate, 0)
	for rows.Next() {
		var id int64
		var name, currentNormalized string
		if err := rows.Scan(&id, &name, &currentNormalized); err != nil {
			_ = rows.Close()
			return 0, err
		}
		normalized := NormalizeActorIdentity(name)
		if normalized != currentNormalized {
			updates = append(updates, actorNameUpdate{id: id, normalized: normalized})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if len(updates) == 0 {
		return 0, nil
	}

	for _, item := range updates {
		if _, err := tx.ExecContext(ctx,
			`UPDATE actors SET normalized_name = ? WHERE id = ?`,
			item.normalized, item.id,
		); err != nil {
			return 0, err
		}
	}
	return len(updates), nil
}

// backfillActorFeedbackNormalizedTargets 仅在未统计变更数量的调用路径中回填推荐反馈演员目标。
func backfillActorFeedbackNormalizedTargets(ctx context.Context, tx *sql.Tx) error {
	_, _, err := backfillActorFeedbackNormalizedTargetsCount(ctx, tx)
	return err
}

// backfillActorFeedbackNormalizedTargetsCount 在给定事务中去重并回填推荐反馈规范化演员目标。
func backfillActorFeedbackNormalizedTargetsCount(ctx context.Context, tx *sql.Tx) (int, int, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, target_value, COALESCE(normalized_target, '')
		FROM homepage_recommendation_feedback
		WHERE action = 'less' AND target_type = 'actor'
		ORDER BY updated_at DESC, created_at DESC, id ASC`)
	if err != nil {
		return 0, 0, err
	}
	type feedbackTargetRow struct {
		id                string
		target            string
		currentNormalized string
	}
	items := make([]feedbackTargetRow, 0)
	for rows.Next() {
		var item feedbackTargetRow
		if err := rows.Scan(&item.id, &item.target, &item.currentNormalized); err != nil {
			_ = rows.Close()
			return 0, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, 0, err
	}
	if err := rows.Close(); err != nil {
		return 0, 0, err
	}

	seen := make(map[string]string, len(items))
	updateNormalized := make(map[string]string)
	duplicateIDs := make([]string, 0)
	for _, item := range items {
		normalized := NormalizeActorIdentity(item.target)
		if normalized == "" {
			continue
		}
		if _, duplicate := seen[normalized]; duplicate {
			duplicateIDs = append(duplicateIDs, item.id)
			continue
		}
		seen[normalized] = item.id
		if item.currentNormalized != normalized {
			updateNormalized[item.id] = normalized
		}
	}
	if len(duplicateIDs) == 0 && len(updateNormalized) == 0 {
		return 0, 0, nil
	}

	for _, id := range duplicateIDs {
		// Keep the complete superseded record while retaining the newest active
		// feedback for the canonical actor, as required by the unique constraint.
		if _, err := tx.ExecContext(ctx, `INSERT INTO data_integrity_quarantine(source_table,source_key,payload_json,reason)
  SELECT 'homepage_recommendation_feedback',id,json_object('id',id,'action',action,'target_type',target_type,'target_value',target_value,
  'normalized_target',normalized_target,'source_movie_id',source_movie_id,'expires_at',expires_at,'created_at',created_at,'updated_at',updated_at),
  'duplicate_actor_feedback' FROM homepage_recommendation_feedback WHERE id=?`, id); err != nil {
			return 0, 0, err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM homepage_recommendation_feedback WHERE id = ?`, id); err != nil {
			return 0, 0, err
		}
	}
	for id, normalized := range updateNormalized {
		if _, err := tx.ExecContext(ctx, `
			UPDATE homepage_recommendation_feedback
			SET normalized_target = ?
			WHERE id = ?`, normalized, id); err != nil {
			return 0, 0, err
		}
	}
	return len(updateNormalized), len(duplicateIDs), nil
}
