package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"curated-backend/internal/contracts"
)

// CompleteMovieUpload makes the replay result durable before allowing cleanup.
func (s *SQLiteStore) CompleteMovieUpload(ctx context.Context, result contracts.MovieImportUploadDTO, now, cleanup, expiry time.Time) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `UPDATE movie_import_upload_sessions SET state='committed',updated_at=?,expires_at='',cleanup_after=?,diagnostic_code='',diagnostic_message='' WHERE upload_id=? AND task_id=? AND state='committing'`, formatMovieImportUploadTime(now), formatMovieImportUploadTime(cleanup), result.UploadID, result.Task.TaskID)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n != 1 {
		return ErrMovieImportUploadStateConflict
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO movie_import_receipts(upload_id,task_id,result_json,expires_at) VALUES(?,?,?,?)`, result.UploadID, result.Task.TaskID, string(data), expiry.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) MovieUploadReceipt(ctx context.Context, uploadID, taskID string, now time.Time) (contracts.MovieImportUploadDTO, error) {
	var result contracts.MovieImportUploadDTO
	var data string
	err := s.db.QueryRowContext(ctx, `SELECT result_json FROM movie_import_receipts WHERE (upload_id=? OR task_id=?) AND expires_at>?`, uploadID, taskID, now.Unix()).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrMovieImportUploadNotFound
	}
	if err != nil {
		return result, err
	}
	err = json.Unmarshal([]byte(data), &result)
	return result, err
}

func (s *SQLiteStore) PurgeMovieUploadReceipts(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM movie_import_receipts WHERE expires_at<=?`, now.Unix())
	return err
}

// NextMovieUploadReceiptExpiry returns zero when no replay receipts remain.
func (s *SQLiteStore) NextMovieUploadReceiptExpiry(ctx context.Context) (time.Time, error) {
	var expiry sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(expires_at) FROM movie_import_receipts`).Scan(&expiry); err != nil || !expiry.Valid {
		return time.Time{}, err
	}
	return time.Unix(expiry.Int64, 0), nil
}
