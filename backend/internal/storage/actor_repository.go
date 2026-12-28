package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
)

func (s *SQLiteStore) GetActorProfileByID(ctx context.Context, id string) (contracts.ActorProfileDTO, error) {
	var name string
	if err := s.db.QueryRowContext(ctx, "SELECT name FROM actors WHERE id=?", id).Scan(&name); err != nil {
		return contracts.ActorProfileDTO{}, err
	}
	profile, err := s.GetActorProfile(ctx, name)
	if err == nil && profile.ActorID != id {
		return contracts.ActorProfileDTO{}, contracts.ErrActorNotFound
	}
	return profile, err
}

// GetActorProfile resolves canonical names and aliases, then loads the canonical row.
func (s *SQLiteStore) GetActorProfile(ctx context.Context, name string) (contracts.ActorProfileDTO, error) {
	identity, err := resolveActorIdentity(ctx, s.db, name)
	if err != nil {
		return contracts.ActorProfileDTO{}, err
	}
	var (
		dto              contracts.ActorProfileDTO
		avatar           sql.NullString
		avatarLocalPath  sql.NullString
		summary          sql.NullString
		homepage         sql.NullString
		provider         sql.NullString
		providerActorID  sql.NullString
		height           int
		birthday         sql.NullString
		profileUpdatedAt sql.NullString
	)
	err = s.db.QueryRowContext(ctx, `
		SELECT id, name, avatar, avatar_local_path, summary, homepage, provider, provider_actor_id, height, birthday, profile_updated_at
		FROM actors WHERE id = ?`, identity.ID,
	).Scan(
		&identity.ID,
		&dto.Name,
		&avatar,
		&avatarLocalPath,
		&summary,
		&homepage,
		&provider,
		&providerActorID,
		&height,
		&birthday,
		&profileUpdatedAt,
	)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return contracts.ActorProfileDTO{}, contracts.ErrActorNotFound
	case err != nil:
		return contracts.ActorProfileDTO{}, err
	}
	dto.ActorID = fmt.Sprint(identity.ID)
	dto.AvatarRemoteURL = strings.TrimSpace(avatar.String)
	dto.AvatarURL = dto.AvatarRemoteURL
	if strings.TrimSpace(avatarLocalPath.String) != "" {
		dto.HasLocalAvatar = true
	}
	dto.Summary = summary.String
	dto.Homepage = homepage.String
	dto.Provider = provider.String
	dto.ProviderActorID = providerActorID.String
	dto.Height = height
	dto.Birthday = birthday.String
	dto.ProfileUpdatedAt = profileUpdatedAt.String
	tagsByID, err := s.loadActorUserTagsForIDs(ctx, []int64{identity.ID})
	if err != nil {
		return contracts.ActorProfileDTO{}, err
	}
	dto.UserTags = tagsByID[identity.ID]
	linksByID, err := s.loadActorExternalLinksForIDs(ctx, []int64{identity.ID})
	if err != nil {
		return contracts.ActorProfileDTO{}, err
	}
	dto.ExternalLinks = linksByID[identity.ID]
	dto.Aliases, err = queryActorMergeStrings(ctx, s.db,
		`SELECT alias FROM actor_aliases WHERE canonical_actor_id = ? ORDER BY id`, identity.ID)
	if err != nil {
		return contracts.ActorProfileDTO{}, err
	}
	return dto, nil
}

// ActorNameExists reports whether a canonical name or alias resolves to an actor.
func (s *SQLiteStore) ActorNameExists(ctx context.Context, name string) (bool, error) {
	_, err := resolveActorIdentity(ctx, s.db, name)
	switch {
	case errors.Is(err, contracts.ErrActorNotFound):
		return false, nil
	case err != nil:
		return false, err
	default:
		return true, nil
	}
}

const sqlActorMissingAvatar = `TRIM(a.avatar) = '' AND TRIM(a.avatar_local_path) = ''`

// ActorNeedingProfileScrape returns the canonical name, or an empty string if
// the actor is unknown or already has a remote or local avatar.
func (s *SQLiteStore) ActorNeedingProfileScrape(ctx context.Context, name string) (string, error) {
	identity, err := resolveActorIdentity(ctx, s.db, name)
	if errors.Is(err, contracts.ErrActorNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var missing bool
	err = s.db.QueryRowContext(ctx, `SELECT `+sqlActorMissingAvatar+` FROM actors a WHERE a.id = ?`, identity.ID).Scan(&missing)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || !missing {
		return "", err
	}
	return identity.Name, nil
}

const (
	defaultActorsNeedingProfileScrapeLimit = 50
	maxActorsNeedingProfileScrapeLimit     = 100
)

// ListActorsNeedingProfileScrape prefers actors with more active titles. Exclude
// normalized names before LIMIT so cooling actors cannot block later batches.
func (s *SQLiteStore) ListActorsNeedingProfileScrape(ctx context.Context, limit int, excludedKeys ...string) ([]string, error) {
	if limit <= 0 {
		limit = defaultActorsNeedingProfileScrapeLimit
	}
	if limit > maxActorsNeedingProfileScrapeLimit {
		limit = maxActorsNeedingProfileScrapeLimit
	}
	excluded, err := json.Marshal(excludedKeys)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.name
		FROM actors a
		INNER JOIN movie_actors ma ON ma.actor_id = a.id
		INNER JOIN movies m ON m.id = ma.movie_id
		WHERE `+sqlMovieActiveClause+`
		  AND `+sqlActorMissingAvatar+`
		  AND a.normalized_name NOT IN (SELECT value FROM json_each(?) WHERE value IS NOT NULL)
		GROUP BY a.id, a.name
		HAVING COUNT(DISTINCT ma.movie_id) > 0
		ORDER BY COUNT(DISTINCT ma.movie_id) DESC, a.name COLLATE NOCASE ASC
		LIMIT ?`, string(excluded), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := make([]string, 0, limit)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return names, nil
}

// FillMissingActorProfile supplements an automatic scrape without replacing
// existing data. Check the avatar again at write time in case a manual scrape
// finished while the provider was running. Only download if the update won.
func (s *SQLiteStore) FillMissingActorProfile(ctx context.Context, p scraper.ActorProfile) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE actors AS a SET
			avatar = ?,
			summary = CASE WHEN TRIM(summary) = '' THEN ? ELSE summary END,
			homepage = CASE WHEN TRIM(homepage) = '' THEN ? ELSE homepage END,
			provider = CASE WHEN provider = '' AND provider_actor_id = '' THEN ? ELSE provider END,
			provider_actor_id = CASE WHEN provider = '' AND provider_actor_id = '' THEN ? ELSE provider_actor_id END,
			height = CASE WHEN height = 0 THEN ? ELSE height END,
			birthday = CASE WHEN birthday = '' THEN ? ELSE birthday END,
			profile_updated_at = ?
		WHERE a.name = ? AND `+sqlActorMissingAvatar, strings.TrimSpace(p.AvatarURL),
		strings.TrimSpace(p.Summary), strings.TrimSpace(p.Homepage),
		strings.TrimSpace(p.Provider), strings.TrimSpace(p.ProviderActorID),
		p.Height, strings.TrimSpace(p.Birthday), nowUTC(), strings.TrimSpace(p.DisplayName))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// UpdateActorProfile persists scraped fields for the library actor row keyed by DisplayName.
func (s *SQLiteStore) UpdateActorProfile(ctx context.Context, p scraper.ActorProfile) error {
	name := strings.TrimSpace(p.DisplayName)
	if name == "" {
		return errors.New("empty actor display name")
	}
	identity, err := resolveActorIdentity(ctx, s.db, name)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE actors SET
			avatar = ?,
			summary = ?,
			homepage = ?,
			provider = ?,
			provider_actor_id = ?,
			height = ?,
			birthday = ?,
			profile_updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(p.AvatarURL),
		strings.TrimSpace(p.Summary),
		strings.TrimSpace(p.Homepage),
		strings.TrimSpace(p.Provider),
		strings.TrimSpace(p.ProviderActorID),
		p.Height,
		strings.TrimSpace(p.Birthday),
		nowUTC(),
		identity.ID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return contracts.ErrActorNotFound
	}
	return nil
}

// ListActors returns paginated actors that appear in at least one library movie (movie_actors),
// with counts and actor-scoped user tags (not movie tags).
func (s *SQLiteStore) ListActors(ctx context.Context, req contracts.ListActorsRequest) (contracts.ListActorsResponse, error) {
	q := strings.TrimSpace(req.Q)
	tagFilter := strings.TrimSpace(req.ActorTag)
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	sort := strings.TrimSpace(strings.ToLower(req.Sort))
	orderSQL := "a.name COLLATE NOCASE ASC"
	if sort == "moviecount" {
		orderSQL = "movie_count DESC, a.name COLLATE NOCASE ASC"
	}

	whereParts := []string{"1=1"}
	args := make([]any, 0, 6)
	if q != "" {
		// 顶栏搜索：canonical name、alias 或演员用户标签子串，均不区分大小写。
		whereParts = append(whereParts, `(
			INSTR(LOWER(a.name), LOWER(?)) > 0
			OR EXISTS (
				SELECT 1 FROM actor_aliases aa
				WHERE aa.canonical_actor_id = a.id AND INSTR(LOWER(aa.alias), LOWER(?)) > 0
			)
			OR EXISTS (
				SELECT 1 FROM actor_user_tags aut
				WHERE aut.actor_id = a.id AND INSTR(LOWER(aut.tag), LOWER(?)) > 0
			)
		)`)
		args = append(args, q, q, q)
	}
	if tagFilter != "" {
		whereParts = append(whereParts, `EXISTS (SELECT 1 FROM actor_user_tags aut WHERE aut.actor_id = a.id AND aut.tag = ?)`)
		args = append(args, tagFilter)
	}
	whereClause := strings.Join(whereParts, " AND ")

	// 仅列出库内仍有影片的演员：movie_actors 且对应 movies 行存在；参演部数 > 0
	countQuery := fmt.Sprintf(
		`SELECT COUNT(DISTINCT a.id) FROM actors a
		 INNER JOIN movie_actors ma ON ma.actor_id = a.id
		 INNER JOIN movies m ON m.id = ma.movie_id
		 WHERE %s AND %s`,
		whereClause, sqlMovieActiveClause,
	)
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return contracts.ListActorsResponse{}, err
	}

	listQuery := fmt.Sprintf(`
		SELECT a.id, a.name, a.avatar, COUNT(DISTINCT ma.movie_id) AS movie_count
			, a.avatar_local_path
		FROM actors a
		INNER JOIN movie_actors ma ON ma.actor_id = a.id
		INNER JOIN movies m ON m.id = ma.movie_id
		WHERE %s AND %s
		GROUP BY a.id, a.name, a.avatar, a.avatar_local_path
		HAVING COUNT(DISTINCT ma.movie_id) > 0
		ORDER BY %s
		LIMIT ? OFFSET ?`, whereClause, sqlMovieActiveClause, orderSQL)

	argsWithPaging := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, listQuery, argsWithPaging...)
	if err != nil {
		return contracts.ListActorsResponse{}, err
	}
	defer rows.Close()

	type row struct {
		id              int64
		name            string
		avatar          string
		avatarLocalPath string
		movieCount      int
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.name, &r.avatar, &r.movieCount, &r.avatarLocalPath); err != nil {
			return contracts.ListActorsResponse{}, err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return contracts.ListActorsResponse{}, err
	}

	if len(list) == 0 {
		return contracts.ListActorsResponse{Total: total, Actors: []contracts.ActorListItemDTO{}}, nil
	}

	ids := make([]int64, len(list))
	for i, r := range list {
		ids[i] = r.id
	}
	tagsByActor, err := s.loadActorUserTagsForIDs(ctx, ids)
	if err != nil {
		return contracts.ListActorsResponse{}, err
	}

	out := make([]contracts.ActorListItemDTO, 0, len(list))
	for _, r := range list {
		if r.movieCount <= 0 {
			continue
		}
		out = append(out, contracts.ActorListItemDTO{
			ActorID:         fmt.Sprint(r.id),
			Name:            r.name,
			AvatarURL:       strings.TrimSpace(r.avatar),
			AvatarRemoteURL: strings.TrimSpace(r.avatar),
			HasLocalAvatar:  strings.TrimSpace(r.avatarLocalPath) != "",
			MovieCount:      r.movieCount,
			UserTags:        tagsByActor[r.id],
		})
	}
	return contracts.ListActorsResponse{Total: total, Actors: out}, nil
}

func (s *SQLiteStore) loadActorUserTagsForIDs(ctx context.Context, ids []int64) (map[int64][]string, error) {
	out := make(map[int64][]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}

	if err := forEachInClauseBatch(ids, func(batch []int64) error {
		query := fmt.Sprintf(
			`SELECT actor_id, tag FROM actor_user_tags WHERE actor_id IN (%s) ORDER BY actor_id, tag`,
			inClausePlaceholders(len(batch)),
		)
		rows, err := s.db.QueryContext(ctx, query, inClauseArgs(batch)...)
		if err != nil {
			return err
		}

		for rows.Next() {
			var actorID int64
			var tag string
			if err := rows.Scan(&actorID, &tag); err != nil {
				_ = rows.Close()
				return err
			}
			out[actorID] = append(out[actorID], tag)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		return rows.Close()
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// ReplaceActorUserTagsByName replaces all actor_user_tags for actors.name (exact).
func (s *SQLiteStore) ReplaceActorUserTagsByName(ctx context.Context, name string, rawTags []string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return contracts.ErrActorNotFound
	}
	tags, err := NormalizeUserTagsForPatch(rawTags)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	identity, err := resolveActorIdentity(ctx, tx, name)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM actor_user_tags WHERE actor_id = ?`, identity.ID); err != nil {
		return err
	}
	for _, t := range tags {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO actor_user_tags (actor_id, tag) VALUES (?, ?)`, identity.ID, t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ActorListItemByName resolves aliases and returns the canonical list row.
func (s *SQLiteStore) ActorListItemByName(ctx context.Context, name string) (contracts.ActorListItemDTO, error) {
	identity, err := resolveActorIdentity(ctx, s.db, name)
	if err != nil {
		return contracts.ActorListItemDTO{}, err
	}
	var avatar string
	var avatarLocalPath string
	var movieCount int
	err = s.db.QueryRowContext(ctx, `
		SELECT a.name, a.avatar, COUNT(ma.movie_id), a.avatar_local_path
		FROM actors a
		LEFT JOIN movie_actors ma ON ma.actor_id = a.id
		WHERE a.id = ?
		GROUP BY a.id, a.name, a.avatar, a.avatar_local_path`, identity.ID,
	).Scan(&identity.Name, &avatar, &movieCount, &avatarLocalPath)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return contracts.ActorListItemDTO{}, contracts.ErrActorNotFound
	case err != nil:
		return contracts.ActorListItemDTO{}, err
	}
	tagsByActor, err := s.loadActorUserTagsForIDs(ctx, []int64{identity.ID})
	if err != nil {
		return contracts.ActorListItemDTO{}, err
	}
	return contracts.ActorListItemDTO{
		ActorID:         fmt.Sprint(identity.ID),
		Name:            identity.Name,
		AvatarURL:       strings.TrimSpace(avatar),
		AvatarRemoteURL: strings.TrimSpace(avatar),
		HasLocalAvatar:  strings.TrimSpace(avatarLocalPath) != "",
		MovieCount:      movieCount,
		UserTags:        tagsByActor[identity.ID],
	}, nil
}

// UpdateActorAvatarCache records the fetch outcome for a cached actor avatar (local path, HTTP status, last error).
func (s *SQLiteStore) UpdateActorAvatarCache(ctx context.Context, actorName, localPath string, httpStatus int, lastErr string) error {
	identity, err := resolveActorIdentity(ctx, s.db, actorName)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE actors SET
			avatar_local_path = ?,
			avatar_last_http_status = ?,
			avatar_last_error = ?,
			avatar_last_fetched_at = ?
		WHERE id = ?`,
		strings.TrimSpace(localPath),
		httpStatus,
		strings.TrimSpace(lastErr),
		nowUTC(),
		identity.ID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return contracts.ErrActorNotFound
	}
	return nil
}

// GetActorAvatarSource returns the remote avatar URL for an actor, or empty string if none set.
func (s *SQLiteStore) GetActorAvatarSource(ctx context.Context, actorName string) (string, error) {
	identity, err := resolveActorIdentity(ctx, s.db, actorName)
	if err != nil {
		return "", err
	}
	var avatar string
	err = s.db.QueryRowContext(ctx, `SELECT avatar FROM actors WHERE id = ?`, identity.ID).Scan(&avatar)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", contracts.ErrActorNotFound
	case err != nil:
		return "", err
	default:
		return strings.TrimSpace(avatar), nil
	}
}

// ActorAvatarLocalStatus reports whether an actor avatar exists on disk and the URL version for that file.
type ActorAvatarLocalStatus struct {
	Ready   bool
	Version string
}

// BatchActorAvatarLocalReady returns which actor names have a cached avatar file on disk within allowed paths.
func (s *SQLiteStore) BatchActorAvatarLocalReady(ctx context.Context, actorNames []string, cacheDir string) (map[string]ActorAvatarLocalStatus, error) {
	return s.batchActorAvatarLocalReady(ctx, actorNames, cacheDir, mediaAssetFileInfoAllowedWithPolicy)
}

func (s *SQLiteStore) batchActorAvatarLocalReady(ctx context.Context, actorNames []string, cacheDir string, inspect func(string, posterPathPolicy) (os.FileInfo, bool)) (map[string]ActorAvatarLocalStatus, error) {
	out := make(map[string]ActorAvatarLocalStatus, len(actorNames))
	if len(actorNames) == 0 {
		return out, nil
	}
	policy := s.loadPosterPathPolicy(ctx, cacheDir)
	if policy.cacheAbs == "" && len(policy.rootAbs) == 0 {
		return out, nil
	}
	names := make([]string, 0, len(actorNames))
	for _, name := range actorNames {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return out, nil
	}

	if err := forEachInClauseBatch(names, func(batch []string) error {
		rows, err := s.db.QueryContext(ctx, fmt.Sprintf(
			`SELECT name, avatar_local_path FROM actors WHERE name IN (%s) AND TRIM(avatar_local_path) != ''`,
			inClausePlaceholders(len(batch)),
		), inClauseArgs(batch)...)
		if err != nil {
			return err
		}

		type assetRow struct{ name, localPath string }
		var assets []assetRow
		for rows.Next() {
			var asset assetRow
			if err := rows.Scan(&asset.name, &asset.localPath); err != nil {
				_ = rows.Close()
				return err
			}
			assets = append(assets, asset)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		// File I/O must never hold the store's only database connection.
		for _, asset := range assets {
			if err := ctx.Err(); err != nil {
				return err
			}
			name, localPath := asset.name, asset.localPath
			absPath, err := absCleanPath(localPath)
			if err != nil {
				continue
			}
			st, ok := inspect(absPath, policy)
			if !ok {
				continue
			}
			out[name] = ActorAvatarLocalStatus{
				Ready:   true,
				Version: localAssetVersionFromStat(st),
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// OpenActorAvatarFile opens the local cached avatar file for an actor after path-policy validation.
func (s *SQLiteStore) OpenActorAvatarFile(ctx context.Context, actorName, cacheDir string) (*os.File, error) {
	identity, err := resolveActorIdentity(ctx, s.db, actorName)
	if err != nil {
		return nil, ErrMovieAssetNotFound
	}
	var localPath string
	err = s.db.QueryRowContext(ctx, `SELECT avatar_local_path FROM actors WHERE id = ? AND TRIM(avatar_local_path) != ''`, identity.ID).Scan(&localPath)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrMovieAssetNotFound
		}
		return nil, err
	}
	absPath, err := absCleanPath(localPath)
	if err != nil {
		return nil, ErrMovieAssetNotFound
	}
	if !s.mediaAssetPathAllowed(ctx, absPath, cacheDir) {
		return nil, ErrMovieAssetForbidden
	}
	f, err := os.Open(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMovieAssetNotFound
		}
		return nil, err
	}
	return f, nil
}
