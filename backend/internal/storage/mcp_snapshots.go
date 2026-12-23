package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"curated-backend/internal/contracts"
)

const (
	MCPSnapshotEntityMovieUserPrefs = "movie_user_prefs"
	MCPSnapshotEntityMovieComment   = "movie_comment"
	MCPSnapshotEntityTopic          = "topic"
	MCPSnapshotEntitySavedView      = "saved_view"
	MCPSnapshotEntityComicBook              = "comic_book"
	MCPSnapshotEntityComicComment           = "comic_comment"
	MCPSnapshotEntityPhotoBook              = "photo_book"
	MCPSnapshotEntityPhotoComment           = "photo_comment"
	MCPSnapshotEntityActorData              = "actor_profile_data"
	MCPSnapshotEntityCuratedFrame           = "curated_frame"
	MCPSnapshotEntityWishlistItem           = "wishlist_item"
	MCPSnapshotEntityRecommendationFeedback = "recommendation_feedback"

	MCPSnapshotBatchStatusOpen              = "open"
	MCPSnapshotBatchStatusClosed            = "closed"
	MCPSnapshotBatchStatusReverted          = "reverted"
	MCPSnapshotBatchStatusPartiallyReverted = "partially_reverted"

	MCPSnapshotEntryStatusApplied  = "applied"
	MCPSnapshotEntryStatusReverted = "reverted"
)

var (
	ErrMCPSnapshotBatchNotFound  = errors.New("mcp snapshot batch not found")
	ErrMCPSnapshotEntryNotFound  = errors.New("mcp snapshot entry not found")
	ErrMCPSnapshotBatchLimit     = errors.New("mcp snapshot batch write limit reached")
	ErrMCPSnapshotInvalidMode    = errors.New("invalid mcp snapshot revert mode")
	ErrMCPSnapshotTopicNotFound  = errors.New("topic not found")
	ErrMCPSnapshotTopicConflict  = errors.New("topic name conflict")
)

// MCPSnapshotWriteContext binds one MCP write to a snapshot batch and batch limit.
type MCPSnapshotWriteContext struct {
	SessionID        string
	BatchID          string
	BatchTitle       string
	ToolName         string
	MaxWritesInBatch int
}

// MCPSnapshotWriteReceipt reports the durable snapshot entry written in the same transaction.
type MCPSnapshotWriteReceipt struct {
	BatchID     string `json:"batchId"`
	EntryID     int64  `json:"entryId"`
	Seq         int    `json:"seq"`
	EntityType  string `json:"entityType"`
	EntityID    string `json:"entityId"`
	EntityLabel string `json:"entityLabel"`
	Action      string `json:"action"`
	Summary     string `json:"summary"`
	Noop        bool   `json:"noop,omitempty"`
}

type mcpMovieUserPrefsState struct {
	Favorite           bool     `json:"favorite"`
	UserRating         *float64 `json:"userRating"`
	UserTitle          *string  `json:"userTitle"`
	UserSummary        *string  `json:"userSummary"`
	UserStudio         *string  `json:"userStudio"`
	UserReleaseDate    *string  `json:"userReleaseDate"`
	UserRuntimeMinutes *int     `json:"userRuntimeMinutes"`
	UserTags           []string `json:"userTags"`
}

type mcpCommentState struct {
	Exists bool   `json:"exists"`
	Body   string `json:"body"`
}

type mcpTopicState struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Aliases     []string `json:"aliases"`
	Hidden      bool     `json:"hidden"`
}

type mcpSavedViewState struct {
	ID      string                     `json:"id"`
	Name    string                     `json:"name"`
	Filters contracts.SavedViewFiltersV1 `json:"filters"`
}

type mcpBookState struct {
	UserTitle  string                 `json:"userTitle"`
	Metadata   contracts.BookMetadata `json:"metadata"`
	IsFavorite *bool                  `json:"isFavorite,omitempty"`
	Rating     *float64               `json:"rating,omitempty"`
	Tags       []string               `json:"tags,omitempty"`
}

type mcpCuratedFrameTagsState struct {
	Tags []string `json:"tags"`
}

type mcpWishlistItemState struct {
	Exists    bool   `json:"exists"`
	Code      string `json:"code"`
	Note      string `json:"note"`
	Completed bool   `json:"completed"`
}

type mcpRecommendationFeedbackState struct {
	Exists        bool   `json:"exists"`
	ID            string `json:"id"`
	Action        string `json:"action"`
	TargetType    string `json:"targetType"`
	TargetValue   string `json:"targetValue"`
	SourceMovieID string `json:"sourceMovieId"`
	ExpiresAt     string `json:"expiresAt"`
}

type mcpActorDataState struct {
	Name          string   `json:"name"`
	UserTags      []string `json:"userTags"`
	ExternalLinks []string `json:"externalLinks"`
}

func newMCPSnapshotBatchID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate snapshot batch id: %w", err)
	}
	return "snap_" + hex.EncodeToString(raw[:]), nil
}

func newTopicID() (string, error) {
	var raw [10]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate topic id: %w", err)
	}
	return "topic_" + hex.EncodeToString(raw[:]), nil
}

// CreateMCPSnapshotBatch opens a new named snapshot batch for an MCP session,
// closing any previous open batch for the same session so writes land cleanly in the new batch.
func (s *SQLiteStore) CreateMCPSnapshotBatch(ctx context.Context, sessionID, title string) (contracts.MCPSnapshotBatchDTO, error) {
	sessionID = strings.TrimSpace(sessionID)
	title = strings.TrimSpace(title)
	now := nowUTC()
	if title == "" {
		title = "MCP Batch " + time.Now().UTC().Format("2006-01-02 15:04:05 UTC")
	}
	if len([]rune(title)) > 160 {
		title = string([]rune(title)[:160])
	}
	id, err := newMCPSnapshotBatchID()
	if err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if sessionID != "" {
		if _, err := tx.ExecContext(ctx,
			`UPDATE mcp_snapshot_batches SET status = ?, closed_at = ?, updated_at = ? WHERE session_id = ? AND status = ?`,
			MCPSnapshotBatchStatusClosed, now, now, sessionID, MCPSnapshotBatchStatusOpen,
		); err != nil {
			return contracts.MCPSnapshotBatchDTO{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO mcp_snapshot_batches (id, session_id, title, source, status, change_count, reverted_count, created_at, updated_at, closed_at, reverted_at)
		VALUES (?, ?, ?, 'mcp', ?, 0, 0, ?, ?, '', '')`,
		id, sessionID, title, MCPSnapshotBatchStatusOpen, now, now,
	); err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}
	return contracts.MCPSnapshotBatchDTO{
		ID:        id,
		SessionID: sessionID,
		Title:     title,
		Source:    "mcp",
		Status:    MCPSnapshotBatchStatusOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// CloseMCPSnapshotBatch closes an active MCP snapshot batch (explicit batchID or the latest open batch for sessionID).
func (s *SQLiteStore) CloseMCPSnapshotBatch(ctx context.Context, sessionID, batchID string) (contracts.MCPSnapshotBatchDTO, error) {
	sessionID = strings.TrimSpace(sessionID)
	batchID = strings.TrimSpace(batchID)
	now := nowUTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if batchID == "" && sessionID != "" {
		err = tx.QueryRowContext(ctx, `
			SELECT id FROM mcp_snapshot_batches
			WHERE session_id = ? AND status = ?
			ORDER BY updated_at DESC, id DESC LIMIT 1`,
			sessionID, MCPSnapshotBatchStatusOpen,
		).Scan(&batchID)
		if errors.Is(err, sql.ErrNoRows) {
			return contracts.MCPSnapshotBatchDTO{}, ErrMCPSnapshotBatchNotFound
		}
		if err != nil {
			return contracts.MCPSnapshotBatchDTO{}, err
		}
	}
	if batchID == "" {
		return contracts.MCPSnapshotBatchDTO{}, ErrMCPSnapshotBatchNotFound
	}

	batch, err := getMCPSnapshotBatchTx(ctx, tx, batchID)
	if err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}
	if batch.Status == MCPSnapshotBatchStatusOpen {
		if _, err := tx.ExecContext(ctx,
			`UPDATE mcp_snapshot_batches SET status = ?, closed_at = ?, updated_at = ? WHERE id = ?`,
			MCPSnapshotBatchStatusClosed, now, now, batchID,
		); err != nil {
			return contracts.MCPSnapshotBatchDTO{}, err
		}
		batch.Status = MCPSnapshotBatchStatusClosed
		batch.ClosedAt = now
		batch.UpdatedAt = now
	}
	if err := tx.Commit(); err != nil {
		return contracts.MCPSnapshotBatchDTO{}, err
	}
	return batch, nil
}

// ListMCPSnapshotBatches returns newest snapshot batches first with total count.
func (s *SQLiteStore) ListMCPSnapshotBatches(ctx context.Context, limit, offset int) (contracts.MCPSnapshotBatchListDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	out := contracts.MCPSnapshotBatchListDTO{
		Items:  []contracts.MCPSnapshotBatchDTO{},
		Limit:  limit,
		Offset: offset,
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mcp_snapshot_batches`).Scan(&out.Total); err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, title, source, status, change_count, reverted_count, created_at, updated_at, closed_at, reverted_at
		FROM mcp_snapshot_batches
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var b contracts.MCPSnapshotBatchDTO
		if err := rows.Scan(&b.ID, &b.SessionID, &b.Title, &b.Source, &b.Status, &b.ChangeCount, &b.RevertedCount, &b.CreatedAt, &b.UpdatedAt, &b.ClosedAt, &b.RevertedAt); err != nil {
			return out, err
		}
		out.Items = append(out.Items, b)
	}
	return out, rows.Err()
}

// GetMCPSnapshotBatchDetail returns one batch summary together with its ordered snapshot entries.
func (s *SQLiteStore) GetMCPSnapshotBatchDetail(ctx context.Context, batchID string) (contracts.MCPSnapshotBatchDetailDTO, error) {
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return contracts.MCPSnapshotBatchDetailDTO{}, ErrMCPSnapshotBatchNotFound
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return contracts.MCPSnapshotBatchDetailDTO{}, err
	}
	defer func() { _ = tx.Rollback() }()

	batch, err := getMCPSnapshotBatchTx(ctx, tx, batchID)
	if err != nil {
		return contracts.MCPSnapshotBatchDetailDTO{}, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, batch_id, seq, tool_name, entity_type, entity_id, entity_label, action, summary, before_json, after_json, status, created_at, reverted_at
		FROM mcp_snapshot_entries
		WHERE batch_id = ?
		ORDER BY seq ASC, id ASC`, batchID)
	if err != nil {
		return contracts.MCPSnapshotBatchDetailDTO{}, err
	}
	defer func() { _ = rows.Close() }()

	entries := []contracts.MCPSnapshotEntryDTO{}
	for rows.Next() {
		var e contracts.MCPSnapshotEntryDTO
		var beforeRaw, afterRaw string
		if err := rows.Scan(&e.ID, &e.BatchID, &e.Seq, &e.ToolName, &e.EntityType, &e.EntityID, &e.EntityLabel, &e.Action, &e.Summary, &beforeRaw, &afterRaw, &e.Status, &e.CreatedAt, &e.RevertedAt); err != nil {
			return contracts.MCPSnapshotBatchDetailDTO{}, err
		}
		e.Before = json.RawMessage(beforeRaw)
		e.After = json.RawMessage(afterRaw)
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return contracts.MCPSnapshotBatchDetailDTO{}, err
	}
	return contracts.MCPSnapshotBatchDetailDTO{
		Batch:   batch,
		Entries: entries,
	}, nil
}

// RevertMCPSnapshotBatch rolls back either a single batch (mode="batch") or the batch plus
// every newer applied entry across subsequent batches (mode="to_before") in strict reverse id order.
func (s *SQLiteStore) RevertMCPSnapshotBatch(ctx context.Context, batchID, mode string, force bool) (contracts.MCPSnapshotRevertResultDTO, error) {
	batchID = strings.TrimSpace(batchID)
	mode = strings.TrimSpace(mode)
	if mode == "" {
		mode = "batch"
	}
	if mode != "batch" && mode != "to_before" {
		return contracts.MCPSnapshotRevertResultDTO{}, ErrMCPSnapshotInvalidMode
	}
	out := contracts.MCPSnapshotRevertResultDTO{
		Mode:      mode,
		Conflicts: []contracts.MCPSnapshotConflictDTO{},
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := getMCPSnapshotBatchTx(ctx, tx, batchID); err != nil {
		return out, err
	}

	var rows *sql.Rows
	if mode == "batch" {
		rows, err = tx.QueryContext(ctx, `
			SELECT id, batch_id, tool_name, entity_type, entity_id, entity_label, action, before_json, after_json
			FROM mcp_snapshot_entries
			WHERE batch_id = ? AND status = ?
			ORDER BY id DESC`, batchID, MCPSnapshotEntryStatusApplied)
	} else {
		var minID sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MIN(id) FROM mcp_snapshot_entries WHERE batch_id = ?`, batchID).Scan(&minID); err != nil {
			return out, err
		}
		if !minID.Valid {
			return out, tx.Commit()
		}
		rows, err = tx.QueryContext(ctx, `
			SELECT id, batch_id, tool_name, entity_type, entity_id, entity_label, action, before_json, after_json
			FROM mcp_snapshot_entries
			WHERE id >= ? AND status = ?
			ORDER BY id DESC`, minID.Int64, MCPSnapshotEntryStatusApplied)
	}
	if err != nil {
		return out, err
	}
	entries, err := scanSnapshotRevertRows(rows)
	if err != nil {
		return out, err
	}
	if err := revertSnapshotEntriesTx(ctx, tx, entries, force, &out); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

// RevertMCPSnapshotEntry rolls back one snapshot entry with conflict checking.
func (s *SQLiteStore) RevertMCPSnapshotEntry(ctx context.Context, entryID int64, force bool) (contracts.MCPSnapshotRevertResultDTO, error) {
	out := contracts.MCPSnapshotRevertResultDTO{
		Mode:      "entry",
		Conflicts: []contracts.MCPSnapshotConflictDTO{},
	}
	if entryID <= 0 {
		return out, ErrMCPSnapshotEntryNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()

	var row snapshotRevertRow
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT id, batch_id, tool_name, entity_type, entity_id, entity_label, action, before_json, after_json, status
		FROM mcp_snapshot_entries WHERE id = ?`, entryID,
	).Scan(&row.id, &row.batchID, &row.toolName, &row.entityType, &row.entityID, &row.entityLabel, &row.action, &row.beforeJSON, &row.afterJSON, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrMCPSnapshotEntryNotFound
	}
	if err != nil {
		return out, err
	}
	if status == MCPSnapshotEntryStatusReverted {
		out.SkippedCount = 1
		return out, tx.Commit()
	}
	if err := revertSnapshotEntriesTx(ctx, tx, []snapshotRevertRow{row}, force, &out); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

type snapshotRevertRow struct {
	id          int64
	batchID     string
	toolName    string
	entityType  string
	entityID    string
	entityLabel string
	action      string
	beforeJSON  string
	afterJSON   string
}

func scanSnapshotRevertRows(rows *sql.Rows) ([]snapshotRevertRow, error) {
	defer func() { _ = rows.Close() }()
	out := []snapshotRevertRow{}
	for rows.Next() {
		var r snapshotRevertRow
		if err := rows.Scan(&r.id, &r.batchID, &r.toolName, &r.entityType, &r.entityID, &r.entityLabel, &r.action, &r.beforeJSON, &r.afterJSON); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func revertSnapshotEntriesTx(ctx context.Context, tx *sql.Tx, entries []snapshotRevertRow, force bool, out *contracts.MCPSnapshotRevertResultDTO) error {
	now := nowUTC()
	touchedBatches := map[string]bool{}
	for _, entry := range entries {
		conflictReason, err := applySingleSnapshotRevertTx(ctx, tx, entry, force)
		if err != nil {
			return err
		}
		if conflictReason != "" {
			out.SkippedCount++
			out.Conflicts = append(out.Conflicts, contracts.MCPSnapshotConflictDTO{
				EntryID:     entry.id,
				BatchID:     entry.batchID,
				EntityType:  entry.entityType,
				EntityID:    entry.entityID,
				EntityLabel: entry.entityLabel,
				Reason:      conflictReason,
			})
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE mcp_snapshot_entries SET status = ?, reverted_at = ? WHERE id = ?`,
			MCPSnapshotEntryStatusReverted, now, entry.id,
		); err != nil {
			return err
		}
		out.RevertedCount++
		touchedBatches[entry.batchID] = true
	}
	for batchID := range touchedBatches {
		if err := refreshMCPSnapshotBatchStatusTx(ctx, tx, batchID, now); err != nil {
			return err
		}
	}
	return nil
}

func applySingleSnapshotRevertTx(ctx context.Context, tx *sql.Tx, entry snapshotRevertRow, force bool) (string, error) {
	switch entry.entityType {
	case MCPSnapshotEntityMovieUserPrefs:
		current, _, err := readMovieUserPrefsSnapshotTx(ctx, tx, entry.entityID)
		if errors.Is(err, ErrMovieNotFoundForPatch) {
			return "entity_missing", nil
		}
		if err != nil {
			return "", err
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpMovieUserPrefsState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreMovieUserPrefsSnapshotTx(ctx, tx, entry.entityID, before)

	case MCPSnapshotEntityMovieComment:
		current, _, err := readMovieCommentSnapshotTx(ctx, tx, entry.entityID)
		if errors.Is(err, ErrMovieNotFound) {
			return "entity_missing", nil
		}
		if err != nil {
			return "", err
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpCommentState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreCommentSnapshotTx(ctx, tx, "library_movie_comments", "movie_id", entry.entityID, before)

	case MCPSnapshotEntityTopic:
		current, exists, err := readTopicSnapshotTx(ctx, tx, entry.entityID)
		if err != nil {
			return "", err
		}
		if !exists {
			if entry.action == "create" {
				return "", nil
			}
			return "entity_missing", nil
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		if entry.action == "create" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM movie_topic_decisions WHERE topic_id = ?`, entry.entityID); err != nil {
				return "", err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM library_topics WHERE id = ?`, entry.entityID); err != nil {
				return "", err
			}
			return "", nil
		}
		var before mcpTopicState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreTopicSnapshotTx(ctx, tx, before)

	case MCPSnapshotEntitySavedView:
		current, exists, err := readSavedViewSnapshotTx(ctx, tx, entry.entityID)
		if err != nil {
			return "", err
		}
		if entry.action == "create" {
			if !exists {
				return "", nil
			}
			if !force && mustCanonicalJSON(current) != entry.afterJSON {
				return "modified_after_snapshot", nil
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM library_saved_views WHERE id = ?`, entry.entityID); err != nil {
				return "", err
			}
			return "", nil
		}
		if !exists {
			return "entity_missing", nil
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpSavedViewState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreSavedViewSnapshotTx(ctx, tx, before)

	case MCPSnapshotEntityComicBook:
		return revertBookSnapshotTx(ctx, tx, "comic", entry, force)

	case MCPSnapshotEntityPhotoBook:
		return revertBookSnapshotTx(ctx, tx, "photo", entry, force)

	case MCPSnapshotEntityComicComment:
		current, _, err := readBookCommentSnapshotTx(ctx, tx, "comic", entry.entityID)
		if errors.Is(err, ErrComicBookNotFound) {
			return "entity_missing", nil
		}
		if err != nil {
			return "", err
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpCommentState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreCommentSnapshotTx(ctx, tx, "comic_book_comments", "comic_id", entry.entityID, before)

	case MCPSnapshotEntityPhotoComment:
		current, _, err := readBookCommentSnapshotTx(ctx, tx, "photo", entry.entityID)
		if errors.Is(err, ErrPhotoBookNotFound) {
			return "entity_missing", nil
		}
		if err != nil {
			return "", err
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpCommentState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreCommentSnapshotTx(ctx, tx, "photo_book_comments", "photo_id", entry.entityID, before)

	case MCPSnapshotEntityActorData:
		current, actorID, err := readActorDataSnapshotTx(ctx, tx, entry.entityID)
		if errors.Is(err, contracts.ErrActorNotFound) {
			return "entity_missing", nil
		}
		if err != nil {
			return "", err
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpActorDataState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreActorDataSnapshotTx(ctx, tx, actorID, before)

	case MCPSnapshotEntityCuratedFrame:
		current, _, err := readCuratedFrameTagsSnapshotTx(ctx, tx, entry.entityID)
		if errors.Is(err, sql.ErrNoRows) {
			return "entity_missing", nil
		}
		if err != nil {
			return "", err
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpCuratedFrameTagsState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		return "", restoreCuratedFrameTagsSnapshotTx(ctx, tx, entry.entityID, before)

	case MCPSnapshotEntityWishlistItem:
		current, err := readWishlistSnapshotTx(ctx, tx, entry.entityID)
		if err != nil {
			return "", err
		}
		if !current.Exists {
			if entry.action == "create" {
				return "", nil
			}
			return "entity_missing", nil
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpWishlistItemState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		if !before.Exists {
			_, err = tx.ExecContext(ctx, `DELETE FROM wishlist_items WHERE id = ?`, entry.entityID)
			return "", err
		}
		_, err = tx.ExecContext(ctx, `UPDATE wishlist_items SET note = ?, completed = ?, version = version + 1, updated_at = ? WHERE id = ?`,
			before.Note, boolToInt(before.Completed), nowUTC(), entry.entityID,
		)
		return "", err

	case MCPSnapshotEntityRecommendationFeedback:
		current, err := readRecommendationFeedbackSnapshotTx(ctx, tx, entry.entityID)
		if err != nil {
			return "", err
		}
		if !current.Exists {
			return "", nil
		}
		if !force && mustCanonicalJSON(current) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
		var before mcpRecommendationFeedbackState
		if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
			return "", err
		}
		if !before.Exists {
			_, err = tx.ExecContext(ctx, `DELETE FROM homepage_recommendation_feedback WHERE id = ?`, entry.entityID)
			return "", err
		}
		return "", nil

	default:
		return "unsupported_entity_type", nil
	}
}

func revertBookSnapshotTx(ctx context.Context, tx *sql.Tx, kind string, entry snapshotRevertRow, force bool) (string, error) {
	current, _, err := readBookSnapshotTx(ctx, tx, kind, entry.entityID)
	if errors.Is(err, ErrComicBookNotFound) || errors.Is(err, ErrPhotoBookNotFound) {
		return "entity_missing", nil
	}
	if err != nil {
		return "", err
	}
	if !force && mustCanonicalJSON(current) != entry.afterJSON {
		// Backward-compatibility check for legacy snapshots written before favorite/rating/tags were captured.
		var afterProbe map[string]any
		_ = json.Unmarshal([]byte(entry.afterJSON), &afterProbe)
		_, hasFav := afterProbe["isFavorite"]
		if hasFav || mustCanonicalJSON(mcpBookState{UserTitle: current.UserTitle, Metadata: current.Metadata}) != entry.afterJSON {
			return "modified_after_snapshot", nil
		}
	}
	var before mcpBookState
	if err := json.Unmarshal([]byte(entry.beforeJSON), &before); err != nil {
		return "", err
	}
	return "", restoreBookSnapshotTx(ctx, tx, kind, entry.entityID, before)
}

func getMCPSnapshotBatchTx(ctx context.Context, tx *sql.Tx, batchID string) (contracts.MCPSnapshotBatchDTO, error) {
	var b contracts.MCPSnapshotBatchDTO
	err := tx.QueryRowContext(ctx, `
		SELECT id, session_id, title, source, status, change_count, reverted_count, created_at, updated_at, closed_at, reverted_at
		FROM mcp_snapshot_batches WHERE id = ?`, batchID,
	).Scan(&b.ID, &b.SessionID, &b.Title, &b.Source, &b.Status, &b.ChangeCount, &b.RevertedCount, &b.CreatedAt, &b.UpdatedAt, &b.ClosedAt, &b.RevertedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrMCPSnapshotBatchNotFound
	}
	return b, err
}

func refreshMCPSnapshotBatchStatusTx(ctx context.Context, tx *sql.Tx, batchID, now string) error {
	var total, reverted int
	var closedAt string
	if err := tx.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM mcp_snapshot_entries WHERE batch_id = ?),
			(SELECT COUNT(*) FROM mcp_snapshot_entries WHERE batch_id = ? AND status = ?),
			closed_at
		FROM mcp_snapshot_batches WHERE id = ?`,
		batchID, batchID, MCPSnapshotEntryStatusReverted, batchID,
	).Scan(&total, &reverted, &closedAt); err != nil {
		return err
	}
	status := MCPSnapshotBatchStatusOpen
	revertedAt := ""
	switch {
	case total > 0 && reverted >= total:
		status = MCPSnapshotBatchStatusReverted
		revertedAt = now
	case reverted > 0:
		status = MCPSnapshotBatchStatusPartiallyReverted
		revertedAt = now
	case closedAt != "":
		status = MCPSnapshotBatchStatusClosed
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE mcp_snapshot_batches
		SET change_count = ?, reverted_count = ?, status = ?, updated_at = ?, reverted_at = ?
		WHERE id = ?`,
		total, reverted, status, now, revertedAt, batchID,
	)
	return err
}

// ensureSnapshotBatchAndRecordTx guarantees an active batch exists, enforces the per-batch write ceiling,
// inserts the entry inside the caller's transaction, and returns the durable receipt.
func ensureSnapshotBatchAndRecordTx(
	ctx context.Context,
	tx *sql.Tx,
	wctx MCPSnapshotWriteContext,
	entityType, entityID, entityLabel, action, summary string,
	beforeVal, afterVal any,
) (MCPSnapshotWriteReceipt, error) {
	now := nowUTC()
	batchID := strings.TrimSpace(wctx.BatchID)
	sessionID := strings.TrimSpace(wctx.SessionID)
	maxInBatch := wctx.MaxWritesInBatch
	if maxInBatch <= 0 {
		maxInBatch = 200
	}

	var currentCount int
	if batchID != "" {
		var status string
		err := tx.QueryRowContext(ctx, `SELECT change_count, status FROM mcp_snapshot_batches WHERE id = ?`, batchID).Scan(&currentCount, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return MCPSnapshotWriteReceipt{}, ErrMCPSnapshotBatchNotFound
		}
		if err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		if status != MCPSnapshotBatchStatusOpen {
			// If explicitly passed batch is already closed/reverted, open a fresh batch instead of failing silently.
			batchID = ""
		}
	}
	if batchID == "" && sessionID != "" {
		err := tx.QueryRowContext(ctx, `
			SELECT id, change_count FROM mcp_snapshot_batches
			WHERE session_id = ? AND status = ?
			ORDER BY updated_at DESC, id DESC LIMIT 1`,
			sessionID, MCPSnapshotBatchStatusOpen,
		).Scan(&batchID, &currentCount)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return MCPSnapshotWriteReceipt{}, err
		}
	}
	if batchID == "" {
		var err error
		batchID, err = newMCPSnapshotBatchID()
		if err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		title := strings.TrimSpace(wctx.BatchTitle)
		if title == "" {
			title = "MCP Session " + time.Now().UTC().Format("2006-01-02 15:04:05 UTC")
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO mcp_snapshot_batches (id, session_id, title, source, status, change_count, reverted_count, created_at, updated_at, closed_at, reverted_at)
			VALUES (?, ?, ?, 'mcp', ?, 0, 0, ?, ?, '', '')`,
			batchID, sessionID, title, MCPSnapshotBatchStatusOpen, now, now,
		); err != nil {
			return MCPSnapshotWriteReceipt{}, err
		}
		currentCount = 0
	}

	if currentCount >= maxInBatch {
		return MCPSnapshotWriteReceipt{}, fmt.Errorf("%w (%d/%d); start a new change batch or raise the limit in Settings -> AI", ErrMCPSnapshotBatchLimit, currentCount, maxInBatch)
	}

	seq := currentCount + 1
	beforeJSON := mustCanonicalJSON(beforeVal)
	afterJSON := mustCanonicalJSON(afterVal)
	res, err := tx.ExecContext(ctx, `
		INSERT INTO mcp_snapshot_entries
			(batch_id, seq, tool_name, entity_type, entity_id, entity_label, action, before_json, after_json, summary, status, created_at, reverted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
		batchID, seq, strings.TrimSpace(wctx.ToolName), entityType, entityID, entityLabel, action,
		beforeJSON, afterJSON, summary, MCPSnapshotEntryStatusApplied, now,
	)
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	entryID, err := res.LastInsertId()
	if err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE mcp_snapshot_batches
		SET change_count = change_count + 1, updated_at = ?
		WHERE id = ?`, now, batchID,
	); err != nil {
		return MCPSnapshotWriteReceipt{}, err
	}
	return MCPSnapshotWriteReceipt{
		BatchID:     batchID,
		EntryID:     entryID,
		Seq:         seq,
		EntityType:  entityType,
		EntityID:    entityID,
		EntityLabel: entityLabel,
		Action:      action,
		Summary:     summary,
	}, nil
}

func mustCanonicalJSON(v any) string {
	if v == nil {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func sortedUniqueStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func readMovieUserPrefsSnapshotTx(ctx context.Context, tx *sql.Tx, movieID string) (mcpMovieUserPrefsState, string, error) {
	var state mcpMovieUserPrefsState
	var code, scrapedTitle string
	var fav int
	var rating sql.NullFloat64
	var userTitle, userSummary, userStudio, userReleaseDate sql.NullString
	var userRuntime sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT code, title, is_favorite, user_rating, user_title, user_summary, user_studio, user_release_date, user_runtime_minutes
		FROM movies WHERE id = ?`, movieID,
	).Scan(&code, &scrapedTitle, &fav, &rating, &userTitle, &userSummary, &userStudio, &userReleaseDate, &userRuntime)
	if errors.Is(err, sql.ErrNoRows) {
		return state, "", ErrMovieNotFoundForPatch
	}
	if err != nil {
		return state, "", err
	}
	state.Favorite = fav != 0
	if rating.Valid {
		v := rating.Float64
		state.UserRating = &v
	}
	if userTitle.Valid {
		v := userTitle.String
		state.UserTitle = &v
	}
	if userSummary.Valid {
		v := userSummary.String
		state.UserSummary = &v
	}
	if userStudio.Valid {
		v := userStudio.String
		state.UserStudio = &v
	}
	if userReleaseDate.Valid {
		v := userReleaseDate.String
		state.UserReleaseDate = &v
	}
	if userRuntime.Valid {
		v := int(userRuntime.Int64)
		state.UserRuntimeMinutes = &v
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT t.name FROM movie_tags mt
		JOIN tags t ON t.id = mt.tag_id
		WHERE mt.movie_id = ? AND t.type = 'user'
		ORDER BY t.name ASC`, movieID)
	if err != nil {
		return state, "", err
	}
	tags := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return state, "", err
		}
		tags = append(tags, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return state, "", err
	}
	_ = rows.Close()
	state.UserTags = sortedUniqueStrings(tags)

	label := strings.TrimSpace(code)
	displayTitle := strings.TrimSpace(scrapedTitle)
	if state.UserTitle != nil && strings.TrimSpace(*state.UserTitle) != "" {
		displayTitle = strings.TrimSpace(*state.UserTitle)
	}
	if label != "" && displayTitle != "" {
		label = label + " · " + displayTitle
	} else if displayTitle != "" {
		label = displayTitle
	} else if label == "" {
		label = movieID
	}
	return state, label, nil
}

func restoreMovieUserPrefsSnapshotTx(ctx context.Context, tx *sql.Tx, movieID string, target mcpMovieUserPrefsState) error {
	fav := 0
	if target.Favorite {
		fav = 1
	}
	var rating any
	if target.UserRating != nil {
		rating = *target.UserRating
	}
	var userTitle, userSummary, userStudio, userReleaseDate any
	if target.UserTitle != nil {
		userTitle = *target.UserTitle
	}
	if target.UserSummary != nil {
		userSummary = *target.UserSummary
	}
	if target.UserStudio != nil {
		userStudio = *target.UserStudio
	}
	if target.UserReleaseDate != nil {
		userReleaseDate = *target.UserReleaseDate
	}
	var userRuntime any
	if target.UserRuntimeMinutes != nil {
		userRuntime = *target.UserRuntimeMinutes
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE movies
		SET is_favorite = ?, user_rating = ?, user_title = ?, user_summary = ?, user_studio = ?, user_release_date = ?, user_runtime_minutes = ?, updated_at = ?
		WHERE id = ?`,
		fav, rating, userTitle, userSummary, userStudio, userReleaseDate, userRuntime, nowUTC(), movieID,
	); err != nil {
		return err
	}
	if err := replaceMovieUserTagsTx(ctx, tx, movieID, target.UserTags); err != nil {
		return err
	}
	return bumpUserTagRevisionTx(ctx, tx, movieID)
}

func readMovieCommentSnapshotTx(ctx context.Context, tx *sql.Tx, movieID string) (mcpCommentState, string, error) {
	var code, title string
	err := tx.QueryRowContext(ctx, `SELECT code, COALESCE(NULLIF(TRIM(user_title), ''), title) FROM movies WHERE id = ?`, movieID).Scan(&code, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return mcpCommentState{}, "", ErrMovieNotFound
	}
	if err != nil {
		return mcpCommentState{}, "", err
	}
	var body string
	err = tx.QueryRowContext(ctx, `SELECT body FROM library_movie_comments WHERE movie_id = ?`, movieID).Scan(&body)
	state := mcpCommentState{}
	if err == nil {
		state.Exists = true
		state.Body = body
	} else if !errors.Is(err, sql.ErrNoRows) {
		return state, "", err
	}
	label := strings.TrimSpace(code)
	if strings.TrimSpace(title) != "" {
		if label != "" {
			label += " · " + strings.TrimSpace(title)
		} else {
			label = strings.TrimSpace(title)
		}
	}
	if label == "" {
		label = movieID
	}
	return state, label, nil
}

func readBookCommentSnapshotTx(ctx context.Context, tx *sql.Tx, kind, bookID string) (mcpCommentState, string, error) {
	table, err := bookMetadataTable(kind)
	if err != nil {
		return mcpCommentState{}, "", err
	}
	var title string
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(TRIM(user_title), ''), title) FROM `+table+` WHERE id = ?`, bookID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		if kind == "comic" {
			return mcpCommentState{}, "", ErrComicBookNotFound
		}
		return mcpCommentState{}, "", ErrPhotoBookNotFound
	}
	if err != nil {
		return mcpCommentState{}, "", err
	}
	commentTable, idCol := "comic_book_comments", "comic_id"
	if kind == "photo" {
		commentTable, idCol = "photo_book_comments", "photo_id"
	}
	var body string
	err = tx.QueryRowContext(ctx, `SELECT body FROM `+commentTable+` WHERE `+idCol+` = ?`, bookID).Scan(&body)
	state := mcpCommentState{}
	if err == nil {
		state.Exists = true
		state.Body = body
	} else if !errors.Is(err, sql.ErrNoRows) {
		return state, "", err
	}
	label := strings.TrimSpace(title)
	if label == "" {
		label = bookID
	}
	return state, label, nil
}

func restoreCommentSnapshotTx(ctx context.Context, tx *sql.Tx, table, idCol, entityID string, target mcpCommentState) error {
	if !target.Exists || strings.TrimSpace(target.Body) == "" {
		_, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+idCol+` = ?`, entityID)
		return err
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO `+table+` (`+idCol+`, body, updated_at) VALUES (?, ?, ?) ON CONFLICT(`+idCol+`) DO UPDATE SET body = excluded.body, updated_at = excluded.updated_at`,
		entityID, target.Body, nowUTC(),
	)
	return err
}

func readTopicSnapshotTx(ctx context.Context, tx *sql.Tx, topicID string) (mcpTopicState, bool, error) {
	var state mcpTopicState
	var aliasesRaw string
	var hiddenInt int
	err := tx.QueryRowContext(ctx, `
		SELECT p.id, t.name, p.description, p.aliases_json, p.hidden
		FROM library_topics p
		JOIN tags t ON t.id = p.tag_id AND t.type = 'user'
		WHERE p.id = ?`, topicID,
	).Scan(&state.ID, &state.Name, &state.Description, &aliasesRaw, &hiddenInt)
	if errors.Is(err, sql.ErrNoRows) {
		return state, false, nil
	}
	if err != nil {
		return state, false, err
	}
	var aliases []string
	_ = json.Unmarshal([]byte(aliasesRaw), &aliases)
	state.Aliases = sortedUniqueStrings(aliases)
	state.Hidden = hiddenInt != 0
	return state, true, nil
}

func restoreTopicSnapshotTx(ctx context.Context, tx *sql.Tx, target mcpTopicState) error {
	var tagID int64
	if err := tx.QueryRowContext(ctx, `SELECT tag_id FROM library_topics WHERE id = ?`, target.ID).Scan(&tagID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tags SET name = ? WHERE id = ? AND type = 'user'`, target.Name, tagID); err != nil {
		return err
	}
	aliasesJSON, err := json.Marshal(sortedUniqueStrings(target.Aliases))
	if err != nil {
		return err
	}
	hidden := 0
	if target.Hidden {
		hidden = 1
	}
	_, err = tx.ExecContext(ctx, `UPDATE library_topics SET description = ?, aliases_json = ?, hidden = ? WHERE id = ?`,
		target.Description, string(aliasesJSON), hidden, target.ID,
	)
	return err
}

func readSavedViewSnapshotTx(ctx context.Context, tx *sql.Tx, viewID string) (mcpSavedViewState, bool, error) {
	var state mcpSavedViewState
	var filtersJSON string
	err := tx.QueryRowContext(ctx, `SELECT id, name, filters_json FROM library_saved_views WHERE id = ?`, viewID).Scan(&state.ID, &state.Name, &filtersJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return state, false, nil
	}
	if err != nil {
		return state, false, err
	}
	if err := json.Unmarshal([]byte(filtersJSON), &state.Filters); err != nil {
		return state, false, err
	}
	return state, true, nil
}

func restoreSavedViewSnapshotTx(ctx context.Context, tx *sql.Tx, target mcpSavedViewState) error {
	filtersJSON, err := json.Marshal(target.Filters)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE library_saved_views
		SET name = ?, normalized_name = ?, schema_version = ?, filters_json = ?, updated_at = ?
		WHERE id = ?`,
		target.Name, normalizedSavedViewName(target.Name), contracts.SavedViewSchemaVersion, string(filtersJSON), savedViewTime(time.Now()), target.ID,
	)
	return err
}

func bookTagTables(kind string) (dictTable, linkTable, idCol string, err error) {
	if kind == "comic" {
		return "comic_tags", "comic_book_tags", "comic_id", nil
	}
	if kind == "photo" {
		return "photo_tags", "photo_book_tags", "photo_id", nil
	}
	return "", "", "", fmt.Errorf("invalid book kind %q", kind)
}

func readBookSnapshotTx(ctx context.Context, tx *sql.Tx, kind, bookID string) (mcpBookState, string, error) {
	table, err := bookMetadataTable(kind)
	if err != nil {
		return mcpBookState{}, "", err
	}
	_, linkTable, idCol, err := bookTagTables(kind)
	if err != nil {
		return mcpBookState{}, "", err
	}
	var state mcpBookState
	var title string
	var userTitle sql.NullString
	var isFav int
	var rating sql.NullFloat64
	err = tx.QueryRowContext(ctx, `SELECT title, user_title, metadata_json, is_favorite, user_rating FROM `+table+` WHERE id = ?`, bookID).Scan(
		&title, &userTitle, &bookMetadataScanner{target: &state.Metadata}, &isFav, &rating,
	)
	if errors.Is(err, sql.ErrNoRows) {
		if kind == "comic" {
			return state, "", ErrComicBookNotFound
		}
		return state, "", ErrPhotoBookNotFound
	}
	if err != nil {
		return state, "", err
	}
	if userTitle.Valid {
		state.UserTitle = userTitle.String
	}
	fav := isFav != 0
	state.IsFavorite = &fav
	if rating.Valid {
		v := rating.Float64
		state.Rating = &v
	}
	rows, err := tx.QueryContext(ctx, `SELECT tag FROM `+linkTable+` WHERE `+idCol+` = ? ORDER BY tag ASC`, bookID)
	if err != nil {
		return state, "", err
	}
	defer rows.Close()
	tags := []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return state, "", err
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return state, "", err
	}
	state.Tags = sortedUniqueStrings(tags)
	label := strings.TrimSpace(state.UserTitle)
	if label == "" {
		label = strings.TrimSpace(title)
	}
	if label == "" {
		label = bookID
	}
	return state, label, nil
}

func restoreBookSnapshotTx(ctx context.Context, tx *sql.Tx, kind, bookID string, target mcpBookState) error {
	table, err := bookMetadataTable(kind)
	if err != nil {
		return err
	}
	dictTable, linkTable, idCol, err := bookTagTables(kind)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(target.Metadata)
	if err != nil {
		return err
	}
	now := nowUTC()
	if target.IsFavorite == nil {
		// Legacy snapshot without favorite/rating/tags: restore only title and metadata.
		_, err = tx.ExecContext(ctx, `UPDATE `+table+` SET user_title = ?, metadata_json = ?, updated_at = ? WHERE id = ?`,
			target.UserTitle, string(raw), now, bookID,
		)
		return err
	}
	var ratingVal any
	if target.Rating != nil {
		ratingVal = *target.Rating
	}
	if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET user_title = ?, metadata_json = ?, is_favorite = ?, user_rating = ?, updated_at = ? WHERE id = ?`,
		target.UserTitle, string(raw), boolToInt(*target.IsFavorite), ratingVal, now, bookID,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+linkTable+` WHERE `+idCol+` = ?`, bookID); err != nil {
		return err
	}
	for _, tag := range sortedUniqueStrings(target.Tags) {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO `+dictTable+` (name, created_at) VALUES (?, ?)`, tag, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO `+linkTable+` (`+idCol+`, tag, created_at) VALUES (?, ?, ?)`, bookID, tag, now); err != nil {
			return err
		}
	}
	return nil
}

func readCuratedFrameTagsSnapshotTx(ctx context.Context, tx *sql.Tx, frameID string) (mcpCuratedFrameTagsState, string, error) {
	var tagsRaw, title string
	err := tx.QueryRowContext(ctx, `SELECT tags_json, title FROM curated_frames WHERE id = ?`, frameID).Scan(&tagsRaw, &title)
	if err != nil {
		return mcpCuratedFrameTagsState{}, "", err
	}
	var tags []string
	_ = json.Unmarshal([]byte(tagsRaw), &tags)
	label := strings.TrimSpace(title)
	if label == "" {
		label = frameID
	}
	return mcpCuratedFrameTagsState{Tags: sortedUniqueStrings(tags)}, label, nil
}

func restoreCuratedFrameTagsSnapshotTx(ctx context.Context, tx *sql.Tx, frameID string, target mcpCuratedFrameTagsState) error {
	raw, err := json.Marshal(sortedUniqueStrings(target.Tags))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE curated_frames SET tags_json = ? WHERE id = ?`, string(raw), frameID)
	return err
}

func readWishlistSnapshotTx(ctx context.Context, tx *sql.Tx, itemID string) (mcpWishlistItemState, error) {
	var st mcpWishlistItemState
	var completed int
	err := tx.QueryRowContext(ctx, `SELECT code, note, completed FROM wishlist_items WHERE id = ?`, itemID).Scan(&st.Code, &st.Note, &completed)
	if errors.Is(err, sql.ErrNoRows) {
		return mcpWishlistItemState{Exists: false}, nil
	}
	if err != nil {
		return st, err
	}
	st.Exists = true
	st.Completed = completed != 0
	return st, nil
}

func readRecommendationFeedbackSnapshotTx(ctx context.Context, tx *sql.Tx, id string) (mcpRecommendationFeedbackState, error) {
	var st mcpRecommendationFeedbackState
	err := tx.QueryRowContext(ctx, `SELECT id, action, target_type, target_value, source_movie_id, expires_at FROM homepage_recommendation_feedback WHERE id = ?`, id).
		Scan(&st.ID, &st.Action, &st.TargetType, &st.TargetValue, &st.SourceMovieID, &st.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return mcpRecommendationFeedbackState{Exists: false}, nil
	}
	if err != nil {
		return st, err
	}
	st.Exists = true
	return st, nil
}

func readActorDataSnapshotTx(ctx context.Context, tx *sql.Tx, actorName string) (mcpActorDataState, int64, error) {
	identity, err := resolveActorIdentity(ctx, tx, strings.TrimSpace(actorName))
	if err != nil {
		return mcpActorDataState{}, 0, err
	}
	state := mcpActorDataState{
		Name:          identity.Name,
		UserTags:      []string{},
		ExternalLinks: []string{},
	}
	tagRows, err := tx.QueryContext(ctx, `SELECT tag FROM actor_user_tags WHERE actor_id = ? ORDER BY tag ASC`, identity.ID)
	if err != nil {
		return state, 0, err
	}
	for tagRows.Next() {
		var t string
		if err := tagRows.Scan(&t); err != nil {
			_ = tagRows.Close()
			return state, 0, err
		}
		state.UserTags = append(state.UserTags, t)
	}
	if err := tagRows.Err(); err != nil {
		_ = tagRows.Close()
		return state, 0, err
	}
	_ = tagRows.Close()
	state.UserTags = sortedUniqueStrings(state.UserTags)

	linkRows, err := tx.QueryContext(ctx, `SELECT url FROM actor_external_links WHERE actor_id = ? ORDER BY sort_order ASC, id ASC`, identity.ID)
	if err != nil {
		return state, 0, err
	}
	for linkRows.Next() {
		var u string
		if err := linkRows.Scan(&u); err != nil {
			_ = linkRows.Close()
			return state, 0, err
		}
		state.ExternalLinks = append(state.ExternalLinks, u)
	}
	if err := linkRows.Err(); err != nil {
		_ = linkRows.Close()
		return state, 0, err
	}
	_ = linkRows.Close()
	return state, identity.ID, nil
}

func restoreActorDataSnapshotTx(ctx context.Context, tx *sql.Tx, actorID int64, target mcpActorDataState) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM actor_user_tags WHERE actor_id = ?`, actorID); err != nil {
		return err
	}
	for _, tag := range sortedUniqueStrings(target.UserTags) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO actor_user_tags (actor_id, tag) VALUES (?, ?)`, actorID, tag); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM actor_external_links WHERE actor_id = ?`, actorID); err != nil {
		return err
	}
	now := nowUTC()
	for i, url := range target.ExternalLinks {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO actor_external_links (actor_id, url, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			actorID, url, i, now, now,
		); err != nil {
			return err
		}
	}
	return nil
}
