package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// transferRuntime 一台 Server 只允许一个磁盘任务。进程退出后按数据库清单由用户恢复。
type transferRuntime struct {
	mu     sync.Mutex
	closed bool
	live   contracts.TransferReport
	cancel context.CancelFunc
	stop   string
	wg     sync.WaitGroup
}

// shutdown 先停止读取再等待当前不可分割的发布或清理操作完成。
func (rt *transferRuntime) shutdown() {
	rt.mu.Lock()
	rt.closed = true
	if rt.cancel != nil {
		rt.cancel()
	}
	rt.mu.Unlock()
	rt.wg.Wait()
}

// summarizeTransfer 从事务记录还原计数，不依赖上次轮询或进程退出时写入的进度。
func summarizeTransfer(j *storage.TransferJob) {
	r := &j.Report
	r.Done = 0
	r.Failed = 0
	r.Copied = 0
	r.Cleaned = 0
	r.Eligible = 0
	r.CleanBytes = 0
	r.Originals = nil
	r.Retained = 0
	r.Issues = []contracts.TransferIssue{}
	for _, g := range j.Items {
		if g.Reason != "" {
			r.Issues = append(r.Issues, contracts.TransferIssue{Code: g.Code, Reason: g.Reason, Path: g.ProblemPath})
		}
		switch g.State {
		case "failed":
			r.Failed++
		case "done", "eligible", "cleaned", "retained":
			r.Done++
			if g.State == "eligible" {
				r.Eligible++
			}
			if g.State == "cleaned" {
				r.Cleaned++
			}
			if g.State == "retained" {
				r.Retained++
			}
			for _, f := range g.Files {
				r.Copied += f.From.Size
				if g.State == "eligible" && f.ID != "" && !f.Removed {
					r.CleanBytes += f.From.Size
					r.Originals = append(r.Originals, f.Source)
				}
			}
		}
	}
}

// transferHistory 读取本机任务，意外退出后不自动恢复磁盘写入或删除。
func (a *App) transferHistory(ctx context.Context, id string) ([]contracts.TransferReport, error) {
	rt := &a.transfers
	headers := []contracts.TransferReport{{ID: id}}
	if id == "" {
		var err error
		headers, err = a.store.TransferHistory(ctx)
		if err != nil {
			return nil, err
		}
	}
	result := make([]contracts.TransferReport, 0, len(headers))
	for _, header := range headers {
		key := header.ID
		if rt.cancel != nil && key == rt.live.ID {
			result = append(result, rt.live)
			continue
		}
		if id == "" && header.State != "running" {
			header.Token = ""
			header.Originals = nil
			result = append(result, header)
			continue
		}
		j, e := a.store.LoadTransfer(ctx, key)
		if e != nil {
			return nil, e
		}
		summarizeTransfer(&j)
		if j.Report.State == "running" {
			j.Report.State = "paused"
			j.Report.Problem = "interrupted"
			j.Report.Token = ""
		}
		result = append(result, j.Report)
	}
	return result, nil
}

// MovieTransfer 管理只读预览、后台复制及独立的原件复核与清理授权。
func (a *App) MovieTransfer(ctx context.Context, q contracts.TransferRequest, busy func(string) bool) ([]contracts.TransferReport, error) {
	rt := &a.transfers
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.closed {
		return nil, contracts.ErrDirectoryChanged
	}
	if q.Action == "status" {
		return a.transferHistory(ctx, q.JobID)
	}
	if q.Action == "pause" || q.Action == "cancel" {
		if rt.cancel == nil || rt.live.ID != q.JobID {
			return nil, contracts.ErrDirectoryChanged
		}
		rt.stop = q.Action
		rt.cancel()
		return []contracts.TransferReport{rt.live}, nil
	}
	if rt.cancel != nil || !a.scanning.CompareAndSwap(false, true) {
		return nil, contracts.ErrScanAlreadyRunning
	}
	releaseRoots := a.store.HoldTransferRoots()
	launched := false
	// 只在工作线程接管扫描锁之后移交释放责任。
	defer func() {
		if !launched {
			releaseRoots()
			a.releaseScan("scan.library")
		}
	}()
	var j storage.TransferJob
	var e error
	action := "copy"
	if q.Action == "preview" || q.Action == "start" {
		if j, e = a.planTransfer(ctx, q); e != nil {
			return nil, e
		}
		if q.Action == "preview" {
			return []contracts.TransferReport{j.Report}, nil
		}
		if q.Token == "" || q.Token != j.Report.Token || j.Report.Problem != "" || j.Report.Movies == 0 {
			return nil, contracts.ErrDirectoryChanged
		}
		j.Report.ID = uuid.NewString()
		j.Report.Token = ""
		j.Report.State = "running"
		j.Report.Phase = "backup"
		j.Report.Operation = "copy"
		j.Report.Planned = j.Report.Movies
		if e = a.store.CreateTransfer(ctx, &j); e != nil {
			return nil, e
		}
	} else {
		if j, e = a.store.LoadTransfer(ctx, q.JobID); e != nil {
			return nil, e
		}
		summarizeTransfer(&j)
		r := &j.Report
		if e = a.transferRoots(ctx, &j); e != nil {
			return nil, e
		}
		switch q.Action {
		case "resume":
			if r.Done == r.Movies {
				return nil, contracts.ErrDirectoryChanged
			}
		case "review":
			if r.Done == 0 || r.Done == r.Cleaned {
				return nil, contracts.ErrDirectoryChanged
			}
			action = "review"
		case "clean":
			if !q.Confirm || q.Token == "" || r.State != "reviewed" || r.Token != q.Token || r.Eligible == 0 {
				return nil, contracts.ErrDirectoryChanged
			}
			action = "clean"
		default:
			return nil, contracts.ErrDirectoryChanged
		}
		r.State = "running"
		r.Token = ""
		r.Originals = nil
		r.Operation = action
		r.Processed = 0
		r.Planned = r.Movies - r.Done
		if action == "review" {
			r.Planned = r.Done - r.Cleaned
		}
		if action == "clean" {
			r.Planned = r.Eligible
		}
		r.Phase = action
		if action == "review" {
			r.Eligible = 0
			r.CleanBytes = 0
		}
		r.Problem = ""
		if e = a.store.SaveTransferHeader(ctx, &j); e != nil {
			return nil, e
		}
	}
	work, cancel := context.WithCancel(a.appCtx)
	rt.cancel = cancel
	rt.live = j.Report
	rt.stop = ""
	rt.wg.Add(1)
	launched = true
	worker := transferWorker{app: a, job: &j, ctx: work, busy: busy, buffer: make([]byte, 1024*1024)}
	go worker.execute(action, releaseRoots)
	return []contracts.TransferReport{rt.live}, nil
}

// execute 备份失败时绝不开始复制。暂停和重启均要求重新授权清理。
func (w *transferWorker) execute(action string, releaseRoots func()) {
	a := w.app
	rt := &a.transfers
	j := w.job
	r := &j.Report
	defer rt.wg.Done()
	defer releaseRoots()
	defer a.releaseScan("scan.library")
	// 只有完整复核正常结束时才签发一次性的清理回执。
	defer func() {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		defer rt.cancel()
		rt.cancel = nil
		summarizeTransfer(j)
		r.State = "completed"
		r.Current = ""
		r.Phase = action
		if w.ctx.Err() != nil || r.Problem != "" {
			r.State = "paused"
			if rt.stop == "cancel" {
				r.State = "cancelled"
			}
		} else if action == "review" {
			r.State = "reviewed"
			if r.Eligible > 0 {
				r.Token = uuid.NewString()
			}
		} else if r.Failed > 0 || r.Retained > 0 {
			r.State = "partial"
		}
		if e := a.store.SaveTransferHeader(context.Background(), j); e != nil {
			a.logger.Error("transfer.finalize", zap.String("jobId", r.ID), zap.Error(e))
		}
	}()
	if action == "copy" {
		if a.transferRoots(w.ctx, j) != nil {
			r.Problem = "offline"
			return
		}
		if err := checkTransferDestination(j.Root); err != nil {
			r.Problem = "destination"
			return
		}
	}
	if r.Backup == "" {
		dir := a.BackupDirectory()
		if dir == "" {
			dir = config.DefaultBackupDirectory()
		}
		name := filepath.Join(dir, "movie-transfer-"+uuid.NewString()+".curated-backup")
		if _, e := a.CreateBackup(w.ctx, name); e != nil {
			if w.ctx.Err() == nil {
				r.Problem = "backup"
			}
			return
		}
		r.Backup = name
		if e := a.store.SaveTransferHeader(w.ctx, j); e != nil {
			r.Problem = "database"
			return
		}
	}
	for i := range j.Items {
		if w.ctx.Err() != nil {
			return
		}
		g := &j.Items[i]
		switch action {
		case "copy":
			if g.State != "ready" && g.State != "failed" {
				continue
			}
		case "review":
			if g.State != "done" && g.State != "eligible" && g.State != "retained" {
				continue
			}
		case "clean":
			if g.State != "eligible" {
				continue
			}
		}
		g.Reason = ""
		g.ProblemPath = ""
		w.publish(action, g.Code, 0)
		e := w.process(g, action)
		if e != nil {
			if w.ctx.Err() != nil {
				return
			}
			if a.transferRoots(w.ctx, j) != nil {
				r.Problem = "offline"
				return
			}
			if errors.Is(e, errTransferSpace) {
				r.Problem = "space"
				return
			}
			g.Reason = "failed"
			if errors.Is(e, storage.ErrFileTrashBusy) {
				g.Reason = "busy"
			} else if errors.Is(e, contracts.ErrDirectoryChanged) {
				g.Reason = "changed"
			}
			g.State = "failed"
			if action != "copy" {
				g.State = "retained"
			}
			a.logger.Warn("transfer.item", zap.String("jobId", r.ID), zap.String("movieId", g.Movie), zap.Error(e))
		} else if action == "review" {
			g.State = "eligible"
		} else if action == "clean" {
			g.State = "cleaned"
		}
		if action != "copy" || e != nil {
			if err := a.store.CheckpointTransfer(w.ctx, r.ID, g); err != nil {
				r.Problem = "database"
				return
			}
		}
		// 运行中只累加本组，完整清单在终态统一汇总。
		r.Processed++
		if action == "copy" && e == nil {
			r.Done++
			for _, f := range g.Files {
				r.Copied += f.From.Size
			}
		} else if action == "review" && e == nil {
			r.Eligible++
		} else if action == "clean" && e == nil {
			r.Cleaned++
		}
	}
}
