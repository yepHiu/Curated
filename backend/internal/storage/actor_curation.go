package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"curated-backend/internal/contracts"
)

var ErrInvalidCuration = errors.New("invalid actor or model change")

type curationKey struct{ subject, model string }

func (k curationKey) record(ctx context.Context, tx *sql.Tx, source string, before, after contracts.CurationValue) error {
	if before.ActorID == after.ActorID && sameUserTagSet(before.Tags, after.Tags) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO actor_curation_history(subject,model,source,created_at,before_json,after_json) VALUES(?,?,?,?,?,?)`, k.subject, k.model, source, nowUTC(), mustCanonicalJSON(before), mustCanonicalJSON(after))
	return err
}

func actorTagsTx(ctx context.Context, tx *sql.Tx, id string) ([]string, error) {
	return queryActorMergeStrings(ctx, tx, `SELECT tag FROM actor_user_tags WHERE actor_id=? ORDER BY tag`, id)
}

func replaceTagsTx(ctx context.Context, tx *sql.Tx, id string, tags []string, source string) error {
	before, err := actorTagsTx(ctx, tx, id)
	if err != nil {
		return err
	}
	tags = sortedUniqueStrings(tags)
	if sameUserTagSet(before, tags) {
		return nil
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM actor_user_tags WHERE actor_id=?`, id); err != nil {
		return err
	}
	for _, tag := range tags {
		if _, err = tx.ExecContext(ctx, `INSERT INTO actor_user_tags(actor_id,tag) VALUES(?,?)`, id, tag); err != nil {
			return err
		}
	}
	return (curationKey{id, ""}).record(ctx, tx, source, contracts.CurationValue{Tags: before}, contracts.CurationValue{Tags: tags})
}

func (s *SQLiteStore) ActorTagOptions(ctx context.Context) ([]contracts.ActorTagOption, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.tag,COUNT(*) FROM actor_user_tags t WHERE EXISTS(SELECT 1 FROM movie_actors ma JOIN movies m ON m.id=ma.movie_id WHERE ma.actor_id=t.actor_id AND `+sqlMovieActiveClause+`) GROUP BY t.tag ORDER BY t.tag COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := []contracts.ActorTagOption{}
	for rows.Next() {
		var tag contracts.ActorTagOption
		if err = rows.Scan(&tag.Name, &tag.Count); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func curationState(ctx context.Context, tx *sql.Tx, sub contracts.CurationSubject) (curationKey, contracts.CurationHistory, error) {
	var k curationKey
	h := contracts.CurationHistory{Changes: []contracts.CurationChange{}}
	var err error
	switch {
	case sub.Name != "" && sub.PhotoID == "" && sub.Model == "":
		a, e := resolveActorIdentity(ctx, tx, sub.Name)
		if e != nil {
			return k, h, e
		}
		if a.Name != sub.Name {
			return k, h, ErrAIWriteConflict
		}
		k.subject = fmt.Sprint(a.ID)
		h.Current.Tags, err = actorTagsTx(ctx, tx, k.subject)
	case sub.PhotoID != "" && sub.Model != "" && sub.Name == "":
		k = curationKey{sub.PhotoID, sub.Model}
		var metadata contracts.BookMetadata
		err = tx.QueryRowContext(ctx, `SELECT metadata_json FROM photo_books WHERE id=? AND detached=0`, sub.PhotoID).Scan(&bookMetadataScanner{target: &metadata})
		if err != nil {
			return k, h, err
		}
		found := false
		for _, credit := range metadata.Models {
			if strings.TrimSpace(credit.Name) == sub.Model {
				found = true
				break
			}
		}
		if !found {
			return k, h, ErrAIWriteConflict
		}
		h.Current, _, err = k.link(ctx, tx)
	default:
		return k, h, ErrInvalidCuration
	}
	if err != nil {
		return k, h, err
	}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM actor_curation_history WHERE subject=? AND model=?`, k.subject, k.model).Scan(&h.Head)
	return k, h, err
}

func scanCurationChange(row interface{ Scan(...any) error }) (contracts.CurationChange, error) {
	var c contracts.CurationChange
	var b, a []byte
	err := row.Scan(&c.ID, &c.Source, &c.CreatedAt, &b, &a)
	if err == nil {
		err = json.Unmarshal(b, &c.Before)
	}
	if err == nil {
		err = json.Unmarshal(a, &c.After)
	}
	return c, err
}

const curationSelect = `SELECT id,source,created_at,before_json,after_json FROM actor_curation_history WHERE subject=? AND model=? `

func (s *SQLiteStore) CurationHistory(ctx context.Context, sub contracts.CurationSubject, cursor int64) (contracts.CurationHistory, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.CurationHistory{}, err
	}
	defer tx.Rollback()
	k, h, err := curationState(ctx, tx, sub)
	if err != nil {
		return h, err
	}
	rows, err := tx.QueryContext(ctx, curationSelect+`AND (?=0 OR id<?) ORDER BY id DESC LIMIT 50`, k.subject, k.model, cursor, cursor)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		c, e := scanCurationChange(rows)
		if e != nil {
			return h, e
		}
		h.Changes = append(h.Changes, c)
	}
	return h, rows.Err()
}

func (s *SQLiteStore) EditCuration(ctx context.Context, edit contracts.CurationEdit) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	k, h, err := curationState(ctx, tx, edit.CurationSubject)
	if err != nil {
		return err
	}
	if edit.Head == nil || *edit.Head != h.Head {
		return ErrAIWriteConflict
	}
	var target contracts.CurationValue
	source := "manual"
	switch {
	case edit.RestoreID > 0 && edit.Tags == nil && edit.ActorID == nil:
		c, e := scanCurationChange(tx.QueryRowContext(ctx, curationSelect+`AND id=?`, k.subject, k.model, edit.RestoreID))
		if e != nil {
			return e
		}
		switch edit.Side {
		case "before":
			target = c.Before
		case "after":
			target = c.After
		default:
			return ErrInvalidCuration
		}
		source = "restore"
	case edit.RestoreID == 0 && k.model == "" && edit.Tags != nil && edit.ActorID == nil:
		target.Tags, err = NormalizeUserTagsForPatch(*edit.Tags)
		if err != nil {
			return err
		}
	case edit.RestoreID == 0 && k.model != "" && edit.ActorID != nil && edit.Tags == nil:
		target.ActorID = *edit.ActorID
	default:
		return ErrInvalidCuration
	}
	if k.model == "" {
		err = replaceTagsTx(ctx, tx, k.subject, target.Tags, source)
	} else {
		if target.ActorID != "" {
			id, e := strconv.ParseInt(target.ActorID, 10, 64)
			if e != nil || id <= 0 {
				return ErrInvalidCuration
			}
			if e = tx.QueryRowContext(ctx, `SELECT name FROM actors WHERE id=?`, id).Scan(&target.ActorName); e != nil {
				return e
			}
			target.ActorID = fmt.Sprint(id)
		}
		err = k.setLink(ctx, tx, source, h.Current, target)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
