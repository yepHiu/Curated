package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storagehealth"
)

// TransferFile 的两端身份分别持久化，跨卷后不能复用旧 inode 或文件索引。
type TransferFile struct {
	Parked, TempID                                   string
	ID, Source, Target, Temp, SHA, Expected, Partial string
	From, To                                         storagehealth.FileIdentity
	Removed                                          bool
}

type TransferItem struct {
	Movie, Code, State, Reason, ProblemPath string
	Files                                   []TransferFile
}

type TransferJob struct {
	Report                     contracts.TransferReport
	Root, FromVolume, ToVolume string
	Items                      []TransferItem `json:"-"`
}

// HoldTransferRoots 阻止正在执行的任务被移除目录配置打断。
func (s *SQLiteStore) HoldTransferRoots() func() {
	s.transferRoots.RLock()
	return s.transferRoots.RUnlock
}

// TransferSources 以分片为单位读取已登记位置，保留失联记录用于预览。
func (s *SQLiteStore) TransferSources(ctx context.Context, root string) ([]TransferItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.id,m.code,f.id,coalesce(nullif(f.original_location,''),f.location),f.status,f.os_file_id,f.file_size,f.file_mtime_ns,f.partial_hash
 FROM movie_files f JOIN movies m ON m.id=f.movie_id WHERE f.trashed_at='' AND f.purge_pending=0 AND coalesce(m.trashed_at,'')='' ORDER BY m.id,f.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TransferItem
	for rows.Next() {
		var movie, code, status string
		var f TransferFile
		if err = rows.Scan(&movie, &code, &f.ID, &f.Source, &status, &f.From.OSFileID, &f.From.Size, &f.From.MtimeNS, &f.Partial); err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(root, f.Source); err != nil || !filepath.IsLocal(rel) {
			continue
		}
		if len(out) == 0 || out[len(out)-1].Movie != movie {
			out = append(out, TransferItem{Movie: movie, Code: code, State: "ready"})
		}
		g := &out[len(out)-1]
		g.Files = append(g.Files, f)
		if status != "present" {
			g.State = "skipped"
			g.Reason = "missing"
			g.ProblemPath = f.Source
		}
	}
	return out, rows.Err()
}

// TransferArt 只读取该作品已登记的本地资源，缓存目录外的处理由迁移计划决定。
func (s *SQLiteStore) TransferArt(ctx context.Context, movie string) ([]string, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT DISTINCT local_path FROM media_assets WHERE movie_id=? AND local_path<>'' ORDER BY local_path`, movie)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var path string
		if e = rows.Scan(&path); e != nil {
			return nil, e
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

// CreateTransfer 将所有初始分组和预览快照一起持久化。
func (s *SQLiteStore) CreateTransfer(ctx context.Context, j *TransferJob) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	raw, e := json.Marshal(j)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO movie_transfers VALUES(?,?,?,?,?)`, j.Report.ID, j.Report.SourceID, j.Report.TargetID, string(raw), nowUTC()); e != nil {
		return e
	}
	for i := range j.Items {
		if e = saveTransferItem(ctx, tx, j.Report.ID, &j.Items[i]); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// SaveTransferHeader 只更新小型头部，避免每次进度变化重写全盘清单。
func (s *SQLiteStore) SaveTransferHeader(ctx context.Context, j *TransferJob) error {
	raw, e := json.Marshal(j)
	if e != nil {
		return e
	}
	_, e = s.db.ExecContext(ctx, `UPDATE movie_transfers SET payload=? WHERE id=?`, string(raw), j.Report.ID)
	return e
}

// TransferHistory 按时间倒序读取任务摘要，不加载历次迁移的逐文件清单。
func (s *SQLiteStore) TransferHistory(ctx context.Context) ([]contracts.TransferReport, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT payload FROM movie_transfers ORDER BY rowid DESC`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var reports []contracts.TransferReport
	for rows.Next() {
		var raw []byte
		var j TransferJob
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &j); e != nil {
			return nil, e
		}
		reports = append(reports, j.Report)
	}
	return reports, rows.Err()
}

// LoadTransfer 根据分组日志重建任务，包括写入头部之前退出的最后一组。
func (s *SQLiteStore) LoadTransfer(ctx context.Context, id string) (TransferJob, error) {
	var j TransferJob
	var raw string
	if e := s.db.QueryRowContext(ctx, `SELECT payload FROM movie_transfers WHERE id=?`, id).Scan(&raw); e != nil {
		return j, e
	}
	if e := json.Unmarshal([]byte(raw), &j); e != nil {
		return j, e
	}
	rows, e := s.db.QueryContext(ctx, `SELECT payload FROM movie_transfer_items WHERE job_id=? ORDER BY rowid`, id)
	if e != nil {
		return j, e
	}
	defer rows.Close()
	for rows.Next() {
		var item TransferItem
		if e = rows.Scan(&raw); e != nil {
			return j, e
		}
		if e = json.Unmarshal([]byte(raw), &item); e != nil {
			return j, e
		}
		j.Items = append(j.Items, item)
	}
	return j, rows.Err()
}

// saveTransferItem 在调用方的文件发布或切换事务内记录分组状态。
func saveTransferItem(ctx context.Context, tx *sql.Tx, id string, g *TransferItem) error {
	raw, e := json.Marshal(g)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO movie_transfer_items VALUES(?,?,?) ON CONFLICT(job_id,movie_id) DO UPDATE SET payload=excluded.payload`, id, g.Movie, string(raw))
	return e
}

// transferKey 使 Windows 不同大小写的扫描路径共用同一保护记录。
func transferKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// guardTransfer 在发布前记录目标身份或在事务切换时登记保留原件。
func guardTransfer(ctx context.Context, tx *sql.Tx, id, path string, f storagehealth.FileIdentity) error {
	_, e := tx.ExecContext(ctx, `INSERT OR REPLACE INTO movie_transfer_guards(path,os_id,size,mtime,job_id) VALUES(?,?,?,?,?)`, transferKey(path), f.OSFileID, f.Size, f.MtimeNS, id)
	return e
}

// TransferProtected 判断本次扫描命中的是保留副本、已发布文件还是新放入的不同文件。
func (s *SQLiteStore) TransferProtected(ctx context.Context, path string) (bool, error) {
	return s.transferGuardMatches(ctx, path, false)
}

// TransferTarget 目标视频正常参与扫描和失联恢复，但禁止自动整理改动用户确认的落盘路径。
func (s *SQLiteStore) TransferTarget(ctx context.Context, path string) (bool, error) {
	return s.transferGuardMatches(ctx, path, true)
}

// transferGuardMatches 以最近一次登记的身份和用途区分目标与保留副本。
func (s *SQLiteStore) transferGuardMatches(ctx context.Context, path string, target bool) (bool, error) {
	var id storagehealth.FileIdentity
	var active bool
	e := s.db.QueryRowContext(ctx, `SELECT os_id,size,mtime,active_target FROM movie_transfer_guards WHERE path=? ORDER BY rowid DESC LIMIT 1`, transferKey(path)).Scan(&id.OSFileID, &id.Size, &id.MtimeNS, &active)
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if active != target {
		return false, nil
	}
	now, e := storagehealth.ReadFileIdentity(path)
	return e != nil || now.OSFileID == "" || id == now, nil
}

// CheckpointTransfer 发布前写入临时文件身份，进程退出后仅允许认领同一个文件。
func (s *SQLiteStore) CheckpointTransfer(ctx context.Context, id string, g *TransferItem) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = saveTransferItem(ctx, tx, id, g); e != nil {
		return e
	}
	for _, f := range g.Files {
		if (g.State == "ready" || g.State == "failed") && f.ID != "" && f.To.OSFileID != "" {
			if e = guardTransfer(ctx, tx, id, f.Target, f.To); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}

// checkTransferRefs 在切换、清理前核对库根、分片及正在写入的字幕。
func checkTransferRefs(ctx context.Context, tx *sql.Tx, j *TransferJob, g *TransferItem, cleanup bool) error {
	r := j.Report
	var ok bool
	if e := tx.QueryRowContext(ctx, `SELECT count(*)=2 FROM library_paths WHERE (id=? AND path=?) OR (id=? AND path=?)`, r.SourceID, r.Source, r.TargetID, j.Root).Scan(&ok); e != nil || !ok {
		return contracts.ErrDirectoryChanged
	}
	for _, f := range g.Files {
		if f.ID == "" {
			continue
		}
		path := f.Source
		if cleanup {
			path = f.Target
		}
		if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movie_files f JOIN movies m ON f.movie_id=m.id WHERE f.id=? AND m.id=? AND f.location=? AND f.status='present' AND f.trashed_at='' AND f.purge_pending=0 AND coalesce(m.trashed_at,'')='' AND NOT EXISTS(SELECT 1 FROM subtitle_jobs WHERE file_id=f.id AND state IN ('queued','running')))`, f.ID, g.Movie, path).Scan(&ok); e != nil || !ok {
			return contracts.ErrDirectoryChanged
		}
		if cleanup {
			if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movie_files WHERE location=? OR original_location=?) OR EXISTS(SELECT 1 FROM media_assets WHERE local_path=?) OR EXISTS(SELECT 1 FROM actors WHERE avatar_local_path=?) OR EXISTS(SELECT 1 FROM subtitle_jobs WHERE json_extract(payload,'$.sourcePath')=?)`, f.Source, f.Source, f.Source, f.Source, f.Source).Scan(&ok); e != nil || ok {
				return contracts.ErrDirectoryChanged
			}
		}
	}
	return nil
}

// verifyTransferAssets 在切换事务内检查迁移期间新增的受管附件，禁止遗漏或改绑旧版本。
func verifyTransferAssets(ctx context.Context, tx *sql.Tx, j *TransferJob, g *TransferItem) error {
	known := map[string]string{}
	videos := map[string]string{}
	for _, f := range g.Files {
		known[f.Source] = f.SHA
		if f.ID != "" {
			videos[f.ID] = f.Source
		}
	}
	art, e := tx.QueryContext(ctx, `SELECT local_path FROM media_assets WHERE movie_id=? AND local_path<>''`, g.Movie)
	if e != nil {
		return e
	}
	defer art.Close()
	for art.Next() {
		var path string
		if e = art.Scan(&path); e != nil {
			return e
		}
		if rel, err := filepath.Rel(j.Report.Source, path); err == nil && filepath.IsLocal(rel) && known[path] == "" {
			return contracts.ErrDirectoryChanged
		}
	}
	if e = art.Err(); e != nil {
		return e
	}
	jobs, e := tx.QueryContext(ctx, `SELECT payload FROM subtitle_jobs WHERE movie_id=? AND state='completed'`, g.Movie)
	if e != nil {
		return e
	}
	defer jobs.Close()
	for jobs.Next() {
		var raw string
		var sub SubtitleRecord
		if e = jobs.Scan(&raw); e != nil {
			return e
		}
		if e = json.Unmarshal([]byte(raw), &sub); e != nil {
			return e
		}
		path, ok := videos[sub.Job.FileID]
		if !ok {
			continue
		}
		if path != sub.SourcePath {
			return contracts.ErrDirectoryChanged
		}
		for _, asset := range sub.Job.Assets {
			if asset.Hash == "" || known[filepath.Join(filepath.Dir(path), "sub", asset.Name)] != asset.Hash {
				return contracts.ErrDirectoryChanged
			}
		}
	}
	return jobs.Err()
}

// CommitTransfer 在同一事务内更新分片身份、资源、主播放路径及回执。
func (s *SQLiteStore) CommitTransfer(ctx context.Context, j *TransferJob, g *TransferItem) error {
	s.fileLifecycle.Lock()
	defer s.fileLifecycle.Unlock()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = checkTransferRefs(ctx, tx, j, g, false); e != nil {
		return e
	}
	if e = verifyTransferAssets(ctx, tx, j, g); e != nil {
		return e
	}
	for _, f := range g.Files {
		if f.ID == "" {
			if _, e = tx.ExecContext(ctx, `UPDATE media_assets SET local_path=?,updated_at=? WHERE movie_id=? AND local_path=?`, f.Target, nowUTC(), g.Movie, f.Source); e != nil {
				return e
			}
			continue
		}
		if _, e = tx.ExecContext(ctx, `UPDATE movie_files SET location=?,os_file_id=?,file_size=?,file_mtime_ns=?,partial_hash=?,last_seen_at=? WHERE id=?`, f.Target, f.To.OSFileID, f.To.Size, f.To.MtimeNS, f.Partial, nowUTC(), f.ID); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE movies SET location=?, updated_at=? WHERE id=? AND location=?`, f.Target, nowUTC(), g.Movie, f.Source); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE subtitle_jobs SET payload=json_set(payload,'$.sourcePath',?,'$.revision',CASE WHEN json_extract(payload,'$.revision')=? THEN ? ELSE json_extract(payload,'$.revision') END) WHERE file_id=? AND json_extract(payload,'$.sourcePath')=?`, f.Target, fmt.Sprintf("%d:%d", f.From.Size, f.From.MtimeNS), fmt.Sprintf("%d:%d", f.To.Size, f.To.MtimeNS), f.ID, f.Source); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE movie_file_recovery_candidates SET status='expired' WHERE status='pending' AND (candidate_file_id=? OR vanished_file_id=?)`, f.ID, f.ID); e != nil {
			return e
		}
		if e = guardTransfer(ctx, tx, j.Report.ID, f.Source, f.From); e != nil {
			return e
		}
		// 正式登记后目标恢复常规扫描，旧副本仍由来源身份保护。
		if _, e = tx.ExecContext(ctx, `UPDATE movie_transfer_guards SET active_target=1 WHERE path=? AND job_id=?`, transferKey(f.Target), j.Report.ID); e != nil {
			return e
		}
	}
	committed := *g
	committed.State = "done"
	if e = saveTransferItem(ctx, tx, j.Report.ID, &committed); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	*g = committed
	s.InvalidateStreamPathCache()
	return nil
}

// CheckTransferCleanup 在短事务中重新确认引用，并在删除后记录每个成功项。
func (s *SQLiteStore) CheckTransferCleanup(ctx context.Context, j *TransferJob, g *TransferItem, remove func() error) error {
	s.fileLifecycle.Lock()
	defer s.fileLifecycle.Unlock()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = checkTransferRefs(ctx, tx, j, g, true); e != nil {
		return e
	}
	if remove == nil {
		return nil
	}
	if e = remove(); e != nil {
		return e
	}
	if e = saveTransferItem(ctx, tx, j.Report.ID, g); e != nil {
		return e
	}
	return tx.Commit()
}
