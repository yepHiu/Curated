package storage

import (
	"context"
	"curated-backend/internal/contracts"
	"fmt"
	"path/filepath"
)

// MovieFilesForWishlist 仅从现有允许的库/缓存路径读取图片用于愿望持久副本。
func (s *SQLiteStore) MovieFilesForWishlist(ctx context.Context, movieID, cacheDir string) ([]WishlistAssetFile, error) {
	policy := s.loadPosterPathPolicy(ctx, cacheDir)
	rows, e := s.db.QueryContext(ctx, `SELECT type,source_url,local_path FROM media_assets WHERE movie_id=? ORDER BY type,created_at,id`, movieID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []WishlistAssetFile{}
	positions := map[string]int{}
	for rows.Next() {
		var f WishlistAssetFile
		if e = rows.Scan(&f.Role, &f.SourceURL, &f.Path); e != nil {
			return nil, e
		}
		f.Position = positions[f.Role]
		positions[f.Role]++
		abs, e := filepath.Abs(f.Path)
		if e != nil || !mediaAssetPathAllowedWithPolicy(abs, policy) {
			continue
		}
		f.Path = abs
		out = append(out, f)
	}
	return out, rows.Err()
}

// WishlistForMovie 返回唯一已确认关联的愿望资料，回收站不参与复用。
func (s *SQLiteStore) WishlistForMovie(ctx context.Context, movieID string) (contracts.WishlistItemDTO, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT l.item_id FROM wishlist_movie_links l JOIN movies m ON m.id=l.movie_id JOIN wishlist_items w ON w.id=l.item_id WHERE l.movie_id=? AND l.excluded=0 AND COALESCE(m.trashed_at,'')='' AND w.state IN ('ready','partial') LIMIT 1`, movieID).Scan(&id)
	if err != nil {
		return contracts.WishlistItemDTO{}, err
	}
	return s.GetWishlist(ctx, id)
}

// FillMovieFromWishlist 在事务中仅补空刮削字段，保留人工覆盖和已有 NFO 数据。
func (s *SQLiteStore) FillMovieFromWishlist(ctx context.Context, movieID string, m contracts.WishlistMetadata) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var count int
	relationsChanged := false
	ownership, e := loadMovieOwnershipMapTx(ctx, tx, movieID)
	if e != nil {
		return e
	}
	isProtected := func(field string) bool {
		r, ok := ownership[field]
		return ok && r.Protected
	}
	ts := nowUTC()
	if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM movie_actors WHERE movie_id=?`, movieID).Scan(&count); e != nil {
		return e
	}
	if actors := stableUniqueValues(m.Actors); !isProtected("actors") && count == 0 && len(actors) > 0 {
		relationsChanged = true
		if e = replaceMovieActors(ctx, tx, movieID, actors); e != nil {
			return e
		}
		if _, _, e = bumpFieldOwnershipTx(ctx, tx, movieID, "actors", "wishlist", m.Provider, false, false, ts); e != nil {
			return e
		}
	}
	if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM movie_tags WHERE movie_id=?`, movieID).Scan(&count); e != nil {
		return e
	}
	if tags := stableUniqueValues(m.Tags); !isProtected("metadata_tags") && count == 0 && len(tags) > 0 {
		relationsChanged = true
		if e = replaceMovieTags(ctx, tx, movieID, tags); e != nil {
			return e
		}
		if _, _, e = bumpFieldOwnershipTx(ctx, tx, movieID, "metadata_tags", "wishlist", m.Provider, false, false, ts); e != nil {
			return e
		}
	}
	var curCode, curTitle, curSummary, curStudio, curReleaseDate string
	var curRuntime int
	if e = tx.QueryRowContext(ctx, `SELECT code, title, summary, studio, runtime_minutes, release_date FROM movies WHERE id=? AND COALESCE(trashed_at,'')=''`, movieID).
		Scan(&curCode, &curTitle, &curSummary, &curStudio, &curRuntime, &curReleaseDate); e != nil {
		return e
	}
	fillTitle := ""
	if !isProtected("title") && (curTitle == "" || curTitle == curCode) && m.Title != "" {
		fillTitle = m.Title
	}
	fillSummary := ""
	if !isProtected("summary") && (curSummary == "" || curSummary == "Metadata pending scrape.") && m.Summary != "" {
		fillSummary = m.Summary
	}
	fillStudio := ""
	if !isProtected("studio") && (curStudio == "" || curStudio == "Unknown") && m.Studio != "" {
		fillStudio = m.Studio
	}
	fillRuntime := 0
	if !isProtected("runtime_minutes") && curRuntime == 0 && m.RuntimeMinutes > 0 {
		fillRuntime = m.RuntimeMinutes
	}
	fillReleaseDate := ""
	if !isProtected("release_date") && curReleaseDate == "" && m.ReleaseDate != "" {
		fillReleaseDate = m.ReleaseDate
	}
	_, e = tx.ExecContext(ctx, `UPDATE movies SET
 title=CASE WHEN ?1!='' THEN ?1 ELSE title END,
 summary=CASE WHEN ?2!='' THEN ?2 ELSE summary END,
 studio=CASE WHEN ?3!='' THEN ?3 ELSE studio END,
 runtime_minutes=CASE WHEN ?4>0 THEN ?4 ELSE runtime_minutes END,
 release_date=CASE WHEN ?5!='' THEN ?5 ELSE release_date END,
 year=CASE WHEN ?5!='' AND LENGTH(?5)>=4 AND CAST(SUBSTR(?5,1,4) AS INTEGER) BETWEEN 1800 AND 3000 THEN CAST(SUBSTR(?5,1,4) AS INTEGER) ELSE year END,
 provider=CASE WHEN provider='' THEN ?6 ELSE provider END,
 homepage=CASE WHEN homepage='' THEN ?7 ELSE homepage END,updated_at=?8 WHERE id=?9 AND COALESCE(trashed_at,'')='' AND (
 ?10 OR ?1!='' OR ?2!='' OR ?3!='' OR ?4>0 OR ?5!='' OR
 (provider='' AND provider<>?6) OR (homepage='' AND homepage<>?7))`,
		fillTitle, fillSummary, fillStudio, fillRuntime, fillReleaseDate, m.Provider, m.Homepage, ts, movieID, relationsChanged)
	if e != nil {
		return e
	}
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"title", fillTitle != ""},
		{"summary", fillSummary != ""},
		{"studio", fillStudio != ""},
		{"runtime_minutes", fillRuntime > 0},
		{"release_date", fillReleaseDate != ""},
	} {
		if f.set {
			if _, _, e = bumpFieldOwnershipTx(ctx, tx, movieID, f.name, "wishlist", m.Provider, false, false, ts); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}

// RegisterWishlistMovieAsset 只填补缺少本地资产的角色，保留已指定图片。
func (s *SQLiteStore) RegisterWishlistMovieAsset(ctx context.Context, movieID string, a WishlistAssetFile, localPath string) error {
	id := movieID + ":" + a.Role
	if a.Role == "preview_image" {
		id = fmt.Sprintf("%s:preview:%02d", movieID, a.Position+1)
	}
	_, e := s.db.ExecContext(ctx, `INSERT INTO media_assets(id,movie_id,type,source_url,local_path,created_at,updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET source_url=excluded.source_url,local_path=excluded.local_path,updated_at=excluded.updated_at WHERE media_assets.local_path=''`, id, movieID, a.Role, a.SourceURL, localPath, nowUTC(), nowUTC())
	if e != nil {
		return e
	}
	switch a.Role {
	case "cover":
		_, e = s.db.ExecContext(ctx, `UPDATE movies SET cover_url=? WHERE id=? AND cover_url=''`, a.SourceURL, movieID)
	case "thumb":
		_, e = s.db.ExecContext(ctx, `UPDATE movies SET thumb_url=? WHERE id=? AND thumb_url=''`, a.SourceURL, movieID)
	}
	return e
}
