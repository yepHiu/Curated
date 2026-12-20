package storage

import (
	"context"
	"encoding/json"

	"curated-backend/internal/contracts"
)

// QueueImportScan persists the work before handing the task ID to the caller.
// Replaying a commit must never reset a running or completed scan.
func (s *SQLiteStore) QueueImportScan(ctx context.Context, task contracts.TaskDTO, batch contracts.ImportScan) (bool, error) {
	data, err := json.Marshal(batch)
	if err != nil {
		return false, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO scan_jobs(task_id,type,status,created_at,import_manifest) VALUES(?,?,?,?,?) ON CONFLICT(task_id) DO NOTHING`, task.TaskID, task.Type, task.Status, task.CreatedAt, string(data))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

type PendingImportScan struct {
	Task  contracts.TaskDTO
	Batch contracts.ImportScan
}

func (s *SQLiteStore) PendingImportScans(ctx context.Context) ([]PendingImportScan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT task_id,type,created_at,import_manifest FROM scan_jobs WHERE import_manifest <> '' AND finished_at='' ORDER BY created_at,rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []PendingImportScan
	for rows.Next() {
		var job PendingImportScan
		var data string
		if err := rows.Scan(&job.Task.TaskID, &job.Task.Type, &job.Task.CreatedAt, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &job.Batch); err != nil {
			return nil, err
		}
		job.Task.Status = contracts.TaskPending
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (s *SQLiteStore) ScanTask(ctx context.Context, id string) (contracts.TaskDTO, error) {
	var t contracts.TaskDTO
	err := s.db.QueryRowContext(ctx, `SELECT task_id,type,status,progress,message,error_code,error_message,created_at,started_at,finished_at FROM scan_jobs WHERE task_id=?`, id).Scan(&t.TaskID, &t.Type, &t.Status, &t.Progress, &t.Message, &t.ErrorCode, &t.ErrorMessage, &t.CreatedAt, &t.StartedAt, &t.FinishedAt)
	return t, err
}
