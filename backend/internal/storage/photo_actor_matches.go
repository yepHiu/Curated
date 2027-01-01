package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"curated-backend/internal/contracts"
)

func (k curationKey) link(ctx context.Context, tx *sql.Tx) (contracts.CurationValue, bool, error) {
	var v contracts.CurationValue
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(a.id,''),COALESCE(a.name,'') FROM photo_model_actors l LEFT JOIN actors a ON l.actor_id=a.id WHERE l.photo_id=? AND l.model=?`, k.subject, k.model).Scan(&v.ActorID, &v.ActorName)
	if errors.Is(err, sql.ErrNoRows) {
		return v, false, nil
	}
	return v, true, err
}

func (k curationKey) setLink(ctx context.Context, tx *sql.Tx, source string, before, after contracts.CurationValue) error {
	if before.ActorID == after.ActorID {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO photo_model_actors(photo_id,model,actor_id) VALUES(?,?,NULLIF(?,'')) ON CONFLICT(photo_id,model) DO UPDATE SET actor_id=excluded.actor_id`, k.subject, k.model, after.ActorID)
	if err != nil {
		return err
	}
	return k.record(ctx, tx, source, before, after)
}

// UNION counts an actor only once even if both the primary name and alias match.
func uniquePhotoActor(ctx context.Context, q actorMergeQueryer, name string) (contracts.CurationValue, error) {
	var v contracts.CurationValue
	key := NormalizeActorIdentity(name)
	if key == "" {
		return v, nil
	}
	err := q.QueryRowContext(ctx, `WITH candidates(id) AS (
		SELECT id FROM actors WHERE normalized_name=?
		UNION SELECT canonical_actor_id FROM actor_aliases WHERE normalized_alias=?
	) SELECT a.id,a.name FROM actors a WHERE a.id=(SELECT MIN(id) FROM candidates HAVING COUNT(*)=1)`, key, key).Scan(&v.ActorID, &v.ActorName)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	return v, err
}

func linkPhotoCredits(ctx context.Context, tx *sql.Tx, id string, models []contracts.BookCredit, source string) (int, error) {
	linked := 0
	for _, credit := range models {
		k := curationKey{id, strings.TrimSpace(credit.Name)}
		if k.model == "" {
			continue
		}
		_, exists, err := k.link(ctx, tx)
		if err != nil {
			return linked, err
		}
		if exists {
			continue
		}
		actor, err := uniquePhotoActor(ctx, tx, k.model)
		if err != nil {
			return linked, err
		}
		if actor.ActorID == "" {
			continue
		}
		if err = k.setLink(ctx, tx, source, contracts.CurationValue{}, actor); err != nil {
			return linked, err
		}
		linked++
	}
	return linked, nil
}

// A removed credit stays dormant so reverting the metadata restores its exact manual assignment.
const activePhotoCredit = `EXISTS (SELECT 1 FROM json_each(pb.metadata_json,'$.models') c WHERE trim(json_extract(c.value,'$.name'))=l.model)`

func (s *SQLiteStore) PhotoActorLinks(ctx context.Context, id string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT l.model,a.name FROM photo_model_actors l JOIN actors a ON a.id=l.actor_id JOIN photo_books pb ON pb.id=l.photo_id WHERE l.photo_id=? AND `+activePhotoCredit, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var model, name string
		if err = rows.Scan(&model, &name); err != nil {
			return nil, err
		}
		out[model] = name
	}
	return out, rows.Err()
}

// Bound each write transaction and resume by stable book ID, never by a changing offset.
func (s *SQLiteStore) BackfillPhotoLinks(ctx context.Context, after string) (contracts.PhotoLinkBatch, error) {
	var page contracts.PhotoLinkBatch
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id,metadata_json FROM photo_books WHERE detached=0 AND id>? AND json_array_length(metadata_json,'$.models')>0 ORDER BY id LIMIT 100`, after)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	type book struct {
		id       string
		metadata contracts.BookMetadata
	}
	var books []book
	for rows.Next() {
		var b book
		if err = rows.Scan(&b.id, &bookMetadataScanner{target: &b.metadata}); err != nil {
			return page, err
		}
		books = append(books, b)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	for _, b := range books {
		n, e := linkPhotoCredits(ctx, tx, b.id, b.metadata.Models, "batch")
		if e != nil {
			return page, e
		}
		page.Checked++
		page.Linked += n
	}
	if len(books) == 100 {
		page.Next = books[len(books)-1].id
	}
	return page, tx.Commit()
}

func mergeActorCuration(ctx context.Context, tx *sql.Tx, build actorMergeBuild) error {
	from := contracts.CurationValue{ActorID: fmt.Sprint(build.source.id), ActorName: build.source.name}
	to := contracts.CurationValue{ActorID: fmt.Sprint(build.target.id), ActorName: build.target.name}
	if err := (curationKey{to.ActorID, ""}).record(ctx, tx, "merge", contracts.CurationValue{Tags: build.target.userTags}, contracts.CurationValue{Tags: build.preview.UserTags.Result}); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT photo_id,model FROM photo_model_actors WHERE actor_id=?`, from.ActorID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var keys []curationKey
	for rows.Next() {
		var k curationKey
		if err = rows.Scan(&k.subject, &k.model); err != nil {
			return err
		}
		keys = append(keys, k)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, k := range keys {
		if err = k.setLink(ctx, tx, "merge", from, to); err != nil {
			return err
		}
	}
	return nil
}
