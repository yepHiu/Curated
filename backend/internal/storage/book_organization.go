package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"curated-backend/internal/contracts"
)

var (
	ErrBookOrganizationNoBooks = errors.New("no books to organize in scope")
	ErrBookOrganizationActive  = errors.New("active book organization task already exists")
)

type bookCoverageRow struct {
	id     string
	title  string
	status string
	reason string
}

// bookOrganizationCoverageTx classifies every active (detached=0) book into
// mutually exclusive buckets: organized, issues, or unorganized.
func bookOrganizationCoverageTx(ctx context.Context, tx *sql.Tx, kind string, visit func(bookCoverageRow)) error {
	table, err := bookMetadataTable(kind)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT b.id,
 COALESCE(NULLIF(TRIM(b.user_title), ''), b.title),
 TRIM(COALESCE(b.metadata_json, '')) NOT IN ('', '{}'),
 COALESCE((
   SELECT i.status FROM ai_book_organization_items i
   JOIN ai_book_organization_jobs j ON j.id = i.job_id
   WHERE j.kind = ? AND i.book_id = b.id
   ORDER BY j.updated_at DESC, j.created_at DESC, j.id DESC
   LIMIT 1
 ), ''),
 COALESCE((
   SELECT i.reason FROM ai_book_organization_items i
   JOIN ai_book_organization_jobs j ON j.id = i.job_id
   WHERE j.kind = ? AND i.book_id = b.id
   ORDER BY j.updated_at DESC, j.created_at DESC, j.id DESC
   LIMIT 1
 ), '')
 FROM `+table+` b WHERE b.detached = 0 ORDER BY b.id`, kind, kind)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var row bookCoverageRow
		var organized bool
		var latestStatus string
		if err = rows.Scan(&row.id, &row.title, &organized, &latestStatus, &row.reason); err != nil {
			return err
		}
		if organized {
			row.status = "organized"
			row.reason = ""
		} else if latestStatus == "failed" || latestStatus == "conflict" {
			row.status = "issues"
		} else {
			row.status = "unorganized"
			row.reason = ""
		}
		visit(row)
	}
	return rows.Err()
}

func (s *SQLiteStore) BookOrganizationStats(ctx context.Context, kind string) (contracts.BookOrganizationStatsDTO, error) {
	stats := contracts.BookOrganizationStatsDTO{}
	if _, err := bookMetadataTable(kind); err != nil {
		return stats, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return stats, err
	}
	defer tx.Rollback()
	err = bookOrganizationCoverageTx(ctx, tx, kind, func(row bookCoverageRow) {
		stats.Total++
		switch row.status {
		case "organized":
			stats.Organized++
		case "issues":
			stats.NeedsAttention++
		default:
			stats.Unorganized++
		}
	})
	return stats, err
}

func (s *SQLiteStore) BookOrganizationIssues(ctx context.Context, kind string, limit, offset int) ([]contracts.BookOrganizationIssueDTO, error) {
	if _, err := bookMetadataTable(kind); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	issues := []contracts.BookOrganizationIssueDTO{}
	seen := 0
	err = bookOrganizationCoverageTx(ctx, tx, kind, func(row bookCoverageRow) {
		if row.status != "issues" {
			return
		}
		if seen >= offset && len(issues) < limit {
			issues = append(issues, contracts.BookOrganizationIssueDTO{
				BookID: row.id,
				Title:  row.title,
				Reason: row.reason,
			})
		}
		seen++
	})
	return issues, err
}

func (s *SQLiteStore) ListBookOrganizations(ctx context.Context, kind string, limit int) ([]contracts.BookOrganizationJob, error) {
	if _, err := bookMetadataTable(kind); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,locale,status,stage,created_at,updated_at,
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status<>'pending'),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status='ready'),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status='applied'),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status IN ('failed','conflict'))
 FROM ai_book_organization_jobs j WHERE kind=? ORDER BY created_at DESC, id DESC LIMIT ?`, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []contracts.BookOrganizationJob{}
	for rows.Next() {
		var j contracts.BookOrganizationJob
		if err = rows.Scan(&j.ID, &j.Kind, &j.Locale, &j.Status, &j.Stage, &j.CreatedAt, &j.UpdatedAt, &j.Total, &j.Processed, &j.PendingReview, &j.Applied, &j.Failed); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

func (s *SQLiteStore) CreateBookOrganization(ctx context.Context, id string, req contracts.BookOrganizationRequest) (string, error) {
	table, err := bookMetadataTable(req.Kind)
	if err != nil {
		return "", err
	}
	scope := req.Scope
	if scope == "" {
		scope = "selected"
	}
	isScoped := scope == "unorganized" || scope == "issues" || scope == "all"
	if !isScoped && scope != "selected" {
		return "", fmt.Errorf("invalid book scope")
	}
	if strings.TrimSpace(req.RequestID) == "" || len(req.RequestID) > 128 {
		return "", fmt.Errorf("invalid request id")
	}
	if isScoped {
		if len(req.BookIDs) != 0 {
			return "", fmt.Errorf("invalid book selection")
		}
	} else if len(req.BookIDs) < 1 || len(req.BookIDs) > 600 {
		return "", fmt.Errorf("invalid book selection")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var old, kind, locale string
	err = tx.QueryRowContext(ctx, `SELECT id,kind,locale FROM ai_book_organization_jobs WHERE request_id=?`, req.RequestID).Scan(&old, &kind, &locale)
	if err == nil {
		if kind != req.Kind || locale != req.Locale {
			return "", ErrAIWriteConflict
		}
		if isScoped {
			return old, nil
		}
		rows, e := tx.QueryContext(ctx, `SELECT book_id FROM ai_book_organization_items WHERE job_id=? ORDER BY position`, old)
		if e != nil {
			return "", e
		}
		ids := []string{}
		for rows.Next() {
			var value string
			if e = rows.Scan(&value); e != nil {
				rows.Close()
				return "", e
			}
			ids = append(ids, value)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return "", e
		}
		if len(ids) != len(req.BookIDs) {
			return "", ErrAIWriteConflict
		}
		for i := range ids {
			if ids[i] != req.BookIDs[i] {
				return "", ErrAIWriteConflict
			}
		}
		return old, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	type targetBook struct{ id, title string }
	targets := []targetBook{}
	if isScoped {
		var active int
		if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_book_organization_jobs WHERE kind=? AND status IN ('queued','running')`, req.Kind).Scan(&active); err != nil {
			return "", err
		}
		if active > 0 {
			return "", ErrBookOrganizationActive
		}
		err = bookOrganizationCoverageTx(ctx, tx, req.Kind, func(row bookCoverageRow) {
			if scope == "all" || row.status == scope {
				targets = append(targets, targetBook{id: row.id, title: row.title})
			}
		})
		if err != nil {
			return "", err
		}
		if len(targets) == 0 {
			return "", ErrBookOrganizationNoBooks
		}
	} else {
		seen := map[string]bool{}
		for _, bookID := range req.BookIDs {
			if bookID == "" || seen[bookID] {
				return "", fmt.Errorf("invalid book selection")
			}
			seen[bookID] = true
			var title string
			if err = tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(TRIM(user_title),''),title) FROM `+table+` WHERE id=?`, bookID).Scan(&title); err != nil {
				return "", err
			}
			targets = append(targets, targetBook{id: bookID, title: title})
		}
	}
	now := nowUTC()
	if _, err = tx.ExecContext(ctx, `INSERT INTO ai_book_organization_jobs VALUES(?,?,?,?,?,?,?,?)`, id, req.RequestID, req.Kind, req.Locale, "queued", "queued", now, now); err != nil {
		return "", err
	}
	for i, target := range targets {
		if _, err = tx.ExecContext(ctx, `INSERT INTO ai_book_organization_items(job_id,book_id,position,title) VALUES(?,?,?,?)`, id, target.id, i, target.title); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

func (s *SQLiteStore) GetBookOrganization(ctx context.Context, id string) (contracts.BookOrganizationJob, error) {
	var j contracts.BookOrganizationJob
	err := s.db.QueryRowContext(ctx, `SELECT id,kind,locale,status,stage,created_at,updated_at,
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status<>'pending'),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status='ready'),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status='applied'),
 (SELECT COUNT(*) FROM ai_book_organization_items WHERE job_id=j.id AND status IN ('failed','conflict'))
 FROM ai_book_organization_jobs j WHERE id=?`, id).Scan(&j.ID, &j.Kind, &j.Locale, &j.Status, &j.Stage, &j.CreatedAt, &j.UpdatedAt, &j.Total, &j.Processed, &j.PendingReview, &j.Applied, &j.Failed)
	return j, err
}

func (s *SQLiteStore) ActiveBookOrganizations(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM ai_book_organization_jobs WHERE status IN ('queued','running') ORDER BY created_at,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *SQLiteStore) BookOrganizationItems(ctx context.Context, id string, limit, offset int) ([]contracts.BookOrganizationItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `SELECT book_id,title,status,revision,snapshot,metadata,reason FROM ai_book_organization_items WHERE job_id=? ORDER BY position LIMIT ? OFFSET ?`, id, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []contracts.BookOrganizationItem{}
	for rows.Next() {
		var item contracts.BookOrganizationItem
		var snapshot, metadata string
		if err = rows.Scan(&item.BookID, &item.Title, &item.Status, &item.Revision, &snapshot, &metadata, &item.Reason); err != nil {
			return nil, err
		}
		if snapshot != "" {
			if err = json.Unmarshal([]byte(snapshot), &item.Before); err != nil {
				return nil, err
			}
		}
		if err = json.Unmarshal([]byte(metadata), &item.Metadata); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *SQLiteStore) BookOrganizationItem(ctx context.Context, id, bookID string) (contracts.BookOrganizationItem, error) {
	// Resolve a bounded position rather than loading the entire job.
	var pos int
	if err := s.db.QueryRowContext(ctx, `SELECT position FROM ai_book_organization_items WHERE job_id=? AND book_id=?`, id, bookID).Scan(&pos); err != nil {
		return contracts.BookOrganizationItem{}, err
	}
	items, err := s.BookOrganizationItems(ctx, id, 1, pos)
	if err != nil {
		return contracts.BookOrganizationItem{}, err
	}
	if len(items) != 1 {
		return contracts.BookOrganizationItem{}, sql.ErrNoRows
	}
	return items[0], nil
}

func refreshBookOrganizationTx(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `UPDATE ai_book_organization_jobs SET
 status=CASE WHEN status='cancelled' THEN status
 WHEN EXISTS(SELECT 1 FROM ai_book_organization_items WHERE job_id=? AND status='pending') THEN status
 WHEN EXISTS(SELECT 1 FROM ai_book_organization_items WHERE job_id=? AND status='ready') THEN 'needs_confirmation'
 WHEN EXISTS(SELECT 1 FROM ai_book_organization_items WHERE job_id=? AND status IN ('failed','conflict')) THEN 'partial_failed' ELSE 'completed' END,
 stage=CASE WHEN status='cancelled' THEN 'stopped'
 WHEN EXISTS(SELECT 1 FROM ai_book_organization_items WHERE job_id=? AND status='pending') THEN stage
 WHEN EXISTS(SELECT 1 FROM ai_book_organization_items WHERE job_id=? AND status='ready') THEN 'reviewing' ELSE 'done' END,
 updated_at=? WHERE id=?`, id, id, id, id, id, nowUTC(), id)
	return err
}

func (s *SQLiteStore) SaveBookOrganizationProposal(ctx context.Context, id, bookID, status, snapshot string, metadata contracts.BookMetadata, reason string) (int, error) {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var revision int
	err = tx.QueryRowContext(ctx, `UPDATE ai_book_organization_items SET status=?,snapshot=?,metadata=?,reason=?,revision=revision+1 WHERE job_id=? AND book_id=? AND status='pending' AND EXISTS(SELECT 1 FROM ai_book_organization_jobs WHERE id=? AND status IN ('queued','running')) RETURNING revision`, status, snapshot, string(raw), reason, id, bookID, id).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrAIWriteConflict
	}
	if err != nil {
		return 0, err
	}
	if err = refreshBookOrganizationTx(ctx, tx, id); err != nil {
		return 0, err
	}
	return revision, tx.Commit()
}

func (s *SQLiteStore) SetBookOrganizationRunning(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE ai_book_organization_jobs SET status='running',stage='recognizing',updated_at=? WHERE id=? AND status IN ('queued','running')`, nowUTC(), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ErrAIWriteConflict
	}
	return nil
}

func (s *SQLiteStore) ControlBookOrganization(ctx context.Context, id, operation string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM ai_book_organization_jobs WHERE id=?`, id).Scan(&status); err != nil {
		return err
	}
	switch operation {
	case "cancel":
		if status != "running" && status != "queued" {
			return ErrAIWriteConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE ai_book_organization_jobs SET status='cancelled',stage='stopped',updated_at=? WHERE id=?`, nowUTC(), id)
	case "retry":
		if status == "running" || status == "queued" || status == "completed" {
			return ErrAIWriteConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE ai_book_organization_items SET status='pending',reason='',snapshot='',metadata='{}',revision=revision+1 WHERE job_id=? AND status IN ('failed','conflict')`, id)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE ai_book_organization_jobs SET status='queued',stage='queued',updated_at=? WHERE id=?`, nowUTC(), id)
		}
		if err == nil {
			err = refreshBookOrganizationTx(ctx, tx, id)
		}
	default:
		return fmt.Errorf("invalid operation")
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

type bookReviewContextKey struct{}
type bookReviewContext struct {
	JobID, BookID string
	Revision      int
}

func WithBookOrganizationReview(ctx context.Context, jobID, bookID string, revision int) context.Context {
	return context.WithValue(ctx, bookReviewContextKey{}, bookReviewContext{jobID, bookID, revision})
}

func finishBookReviewTx(ctx context.Context, tx *sql.Tx, id, bookID string, revision int, status, reason string) error {
	res, err := tx.ExecContext(ctx, `UPDATE ai_book_organization_items SET status=?,reason=? WHERE job_id=? AND book_id=? AND revision=? AND status='ready'`, status, reason, id, bookID, revision)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ErrAIWriteConflict
	}
	return refreshBookOrganizationTx(ctx, tx, id)
}

func (s *SQLiteStore) FinishBookReview(ctx context.Context, id, bookID string, revision int, status, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = finishBookReviewTx(ctx, tx, id, bookID, revision, status, reason); err != nil {
		return err
	}
	return tx.Commit()
}
