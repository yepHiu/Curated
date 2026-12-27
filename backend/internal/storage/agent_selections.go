package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"curated-backend/internal/contracts"
)

// Identifiers and expressions come only from this fixed catalog, never the request.
type selectionResource struct{ prefix, table, target, display string }

var selectionResources = map[string]selectionResource{
	"movie":    {"MV", "movies", "movieId", `r.code, r.title, '', COALESCE(r.trashed_at,'')<>''`},
	"frame":    {"FR", "curated_frames", "frameId", `r.code, printf('%02d:%02d:%02d',r.position_sec/3600,(r.position_sec/60)%60,r.position_sec%60), '', 0`},
	"comic":    {"CM", "comic_books", "comicId", `COALESCE(NULLIF(TRIM(r.user_title), ''), r.title), COALESCE(json_extract(r.metadata_json,'$.authors[0].name'),''), r.cover_page_index, 0`},
	"photo":    {"PH", "photo_books", "photoId", `COALESCE(NULLIF(TRIM(r.user_title), ''), r.title), COALESCE(json_extract(r.metadata_json,'$.models[0].name'),''), r.cover_page_index, 0`},
	"actor":    {"AC", "actors", "actorId", `r.name, '', r.avatar_local_path, 0`},
	"wishlist": {"WL", "wishlist_items", "itemId", `r.code, CASE WHEN EXISTS(SELECT 1 FROM wishlist_movie_links l WHERE l.item_id=r.id AND l.excluded=0) THEN 'in_library' WHEN r.completed THEN 'completed' ELSE 'pending' END, (SELECT a.id FROM wishlist_assets a WHERE a.item_id=r.id AND a.generation=r.generation ORDER BY CASE a.role WHEN 'thumb' THEN 0 WHEN 'cover' THEN 1 ELSE 2 END,a.position LIMIT 1), 0`},
}

func (s *SQLiteStore) SelectionScope(ctx context.Context) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT id FROM agent_selection_scope").Scan(&id)
	return id, err
}

func selectionCode(prefix string) string {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	var b [8]byte
	rand.Read(b[:])
	for i, v := range b {
		b[i] = alphabet[int(v)%len(alphabet)]
	}
	return prefix + "-" + string(b[:4]) + "-" + string(b[4:])
}

func selectionTime(unix int64) string { return time.Unix(unix, 0).UTC().Format(time.RFC3339) }

func (s *SQLiteStore) CreateSelection(ctx context.Context, req contracts.SelectionRequest, now time.Time) (contracts.SelectionHeader, error) {
	return s.createSelection(ctx, req, now, selectionCode)
}
func (s *SQLiteStore) createSelection(ctx context.Context, req contracts.SelectionRequest, now time.Time, generate func(string) string) (contracts.SelectionHeader, error) {
	var zero contracts.SelectionHeader
	spec, ok := selectionResources[req.Kind]
	if !ok || len(req.IDs) < 1 || len(req.IDs) > 100 || req.Kind == "frame" && len(req.IDs) > 20 || len(req.RequestID) < 16 || len(req.RequestID) > 100 || len(req.RevokeKey) < 32 || len(req.RevokeKey) > 128 {
		return zero, contracts.ErrSelectionInput
	}
	seen := map[string]bool{}
	for _, id := range req.IDs {
		if id == "" || len(id) > 512 || strings.TrimSpace(id) != id || seen[id] {
			return zero, contracts.ErrSelectionInput
		}
		seen[id] = true
	}
	payload, _ := json.Marshal(req)
	fingerprint := sha256.Sum256(payload)
	key := sha256.Sum256([]byte(req.RevokeKey))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	var code string
	var started, expires int64
	var previous []byte
	err = tx.QueryRowContext(ctx, `SELECT code,created,expires,fingerprint FROM agent_selections WHERE request_id=?`, req.RequestID).Scan(&code, &started, &expires, &previous)
	if err == nil {
		if !bytes.Equal(previous, fingerprint[:]) {
			return zero, contracts.ErrSelectionInput
		}
		if expires <= now.Unix() {
			return zero, contracts.ErrSelectionUnavailable
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		var count int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM agent_selections WHERE created>?`, now.Unix()-60).Scan(&count); err != nil {
			return zero, err
		}
		if count >= 60 {
			return zero, contracts.ErrSelectionRate
		}
		started, expires = now.Unix(), now.Add(24*time.Hour).Unix()
		for attempt := 0; attempt < 8; attempt++ {
			candidate := generate(spec.prefix)
			res, e := tx.ExecContext(ctx, `INSERT INTO agent_selections(code,kind,count,created,expires,request_id,fingerprint,revoke_hash) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(code) DO NOTHING`, candidate, req.Kind, len(req.IDs), started, expires, req.RequestID, fingerprint[:], key[:])
			if e != nil {
				return zero, e
			}
			if n, _ := res.RowsAffected(); n == 1 {
				code = candidate
				break
			}
		}
		if code == "" {
			return zero, contracts.ErrSelectionRate
		}
		// Exact text comparison also excludes noncanonical numeric actor IDs.
		query := fmt.Sprintf(`INSERT INTO agent_selection_items(code,ordinal,%s_id) SELECT ?,?,id FROM %s WHERE id=? AND CAST(id AS TEXT)=?`, req.Kind, spec.table)
		for i, id := range req.IDs {
			result, e := tx.ExecContext(ctx, query, code, i+1, id, id)
			if e != nil {
				return zero, e
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return zero, contracts.ErrSelectionInput
			}
		}
	} else {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, err
	}
	return contracts.SelectionHeader{Kind: req.Kind, Code: code, Count: len(req.IDs), CreatedAt: selectionTime(started), ExpiresAt: selectionTime(expires)}, nil
}

// The recorded kind determines access. No member is loaded before this check.
func (s *SQLiteStore) ResolveSelection(ctx context.Context, code string, offset, limit int, now time.Time, allowed func(string) bool) (contracts.SelectionPage, error) {
	var page contracts.SelectionPage
	if offset < 0 || limit < 1 || limit > 100 {
		return page, contracts.ErrSelectionInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	var created, expires int64
	err = tx.QueryRowContext(ctx, `SELECT code,kind,count,created,expires FROM agent_selections WHERE code=? AND expires>? AND request_id IS NOT NULL`, strings.ToUpper(strings.TrimSpace(code)), now.Unix()).Scan(&page.Code, &page.Kind, &page.Count, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return page, contracts.ErrSelectionUnavailable
	}
	if err != nil {
		return page, err
	}
	spec, ok := selectionResources[page.Kind]
	if !ok || !allowed(page.Kind) {
		return contracts.SelectionPage{}, contracts.ErrSelectionDisabled
	}
	page.CreatedAt, page.ExpiresAt = selectionTime(created), selectionTime(expires)
	query := fmt.Sprintf(`SELECT i.ordinal,i.merged,r.id,%s FROM agent_selection_items i LEFT JOIN %s r ON r.id=i.%s_id WHERE i.code=? AND i.ordinal>? ORDER BY i.ordinal LIMIT ?`, spec.display, spec.table, page.Kind)
	rows, err := tx.QueryContext(ctx, query, page.Code, offset, limit)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	page.Items = []contracts.SelectionItem{}
	for rows.Next() {
		var item contracts.SelectionItem
		var merged, trashed bool
		var id, label, caption, asset sql.NullString
		if err = rows.Scan(&item.Index, &merged, &id, &label, &caption, &asset, &trashed); err != nil {
			return page, err
		}
		switch {
		case merged:
			item.Status = "merged"
		case !id.Valid:
			item.Status = "missing"
		case trashed:
			item.Status = "trashed"
		default:
			item.Status = "available"
			item.Target = map[string]string{spec.target: id.String}
			item.Label = label.String
			item.Caption = caption.String
			item.Thumbnail = selectionThumbnail(page.Kind, id.String, label.String, asset.String)
		}
		page.Items = append(page.Items, item)
	}
	if end := offset + len(page.Items); end < page.Count {
		page.NextOffset = &end
	}
	return page, rows.Err()
}

func selectionThumbnail(kind, id, label, asset string) string {
	id = url.PathEscape(id)
	switch kind {
	case "movie":
		return "/api/library/movies/" + id + "/asset/cover"
	case "frame":
		return "/api/curated-frames/" + id + "/thumbnail"
	case "photo", "comic":
		return "/api/library/" + kind + "s/books/" + id + "/pages/" + asset + "/thumbnail"
	case "actor":
		if asset != "" {
			return "/api/library/actors/" + url.PathEscape(label) + "/asset/avatar"
		}
	case "wishlist":
		if asset != "" {
			return "/api/wishlist/items/" + id + "/assets/" + url.PathEscape(asset) + "?thumbnail=1"
		}
	}
	return ""
}

// Retain only the code and rate-limit timestamp after revocation/expiry.
func (s *SQLiteStore) RevokeSelection(ctx context.Context, code, key string) error {
	if code == "" || key == "" {
		return contracts.ErrSelectionInput
	}
	hash := sha256.Sum256([]byte(key))
	return s.purgeSelections(ctx, code, `code=? AND revoke_hash=?`, code, hash[:])
}
func (s *SQLiteStore) CleanSelections(ctx context.Context, now time.Time) error {
	return s.purgeSelections(ctx, "", `expires<=? AND request_id IS NOT NULL`, now.Unix())
}
func (s *SQLiteStore) purgeSelections(ctx context.Context, code, where string, args ...any) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM agent_selection_items WHERE code IN (SELECT code FROM agent_selections WHERE `+where+`)`, args...); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE agent_selections SET kind='', count=0, expires=0,request_id=NULL,fingerprint=NULL,revoke_hash=NULL WHERE `+where, args...)
	if err != nil {
		return err
	}
	if code != "" {
		if n, _ := res.RowsAffected(); n == 0 {
			var active bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agent_selections WHERE code=? AND request_id IS NOT NULL)`, code).Scan(&active); err != nil {
				return err
			}
			if active {
				return contracts.ErrSelectionUnavailable
			}
		}
	}
	return tx.Commit()
}
