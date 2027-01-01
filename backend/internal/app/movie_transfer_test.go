package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// TestMovieTransfer 真实 SQLite 和临时文件覆盖分片、关联资源、重启、冲突及清理保护。
func TestMovieTransfer(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DatabasePath = filepath.Join(dir, "test.db")
	cfg.CacheDir = filepath.Join(dir, "cache")
	cfg.BackupDirectory = filepath.Join(dir, "backup")
	cfg.OrganizeLibrary = false
	// must 为磁盘和数据库操作保留调用位置。
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	store, e := storage.NewSQLiteStore(cfg.DatabasePath)
	must(e)
	defer store.Close()
	must(store.Migrate(ctx))
	// root 仅注册测试专用存储目录。
	root := func(name string) contracts.LibraryPathDTO {
		p := filepath.Join(dir, name)
		must(os.MkdirAll(p, 0755))
		v, e := store.AddLibraryPath(ctx, p, name)
		must(e)
		return v
	}
	src, dst := root("old"), root("new")
	nested := root("old/nested")
	// write 生成可重复校验的合成素材。
	write := func(base, name, content string) string {
		p := filepath.Join(base, name)
		must(os.MkdirAll(filepath.Dir(p), 0755))
		must(os.WriteFile(p, []byte(content), 0600))
		return p
	}
	// register 构造正常扫描产生的文件身份。
	register := func(code, name string) storage.ScanReconcileOutcome {
		p := write(src.Path, name, name)
		id, e := transferIdentity(p)
		must(e)
		v, e := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: p, Number: code}, storage.ScannedFileIdentity{Size: id.Size, OSFileID: id.OSFileID, MtimeNS: id.MtimeNS})
		must(e)
		return v
	}
	first := register("ABC-101", "ABC-101/ABC-101-CD1.mp4")
	second := register("ABC-101", "ABC-101/ABC-101-CD2.mp4")
	register("ABC-102", "ABC-102.mp4")
	register("ABC-103", "ABC-103.mp4")
	must(store.UpsertPlaybackProgress(contracts.WithMovieFileSelection(ctx, first.FileID), first.MovieID, 35, 100))
	write(src.Path, "ABC-101/movie.nfo", "nfo")
	write(src.Path, "ABC-101/ABC-101-CD1.zh.srt", "subtitle")
	write(src.Path, "ABC-101/sub/generated.srt", "managed")
	write(src.Path, "unrelated.mp4", "unregistered")
	must(store.SaveSubtitleRecord(ctx, storage.SubtitleRecord{Job: contracts.SubtitleJob{ID: "test", FileID: second.FileID, MovieID: first.MovieID, State: "completed", Assets: []contracts.SubtitleAsset{{Name: "generated.srt", Hash: fmt.Sprintf("%x", sha256.Sum256([]byte("managed")))}}}, RequestID: "test", SourcePath: filepath.Join(src.Path, "ABC-101/ABC-101-CD2.mp4")}))
	a := newTestApp(t, store, cfg)
	// 关闭最后一个实例，模拟应用重新启动。
	defer func() { a.Close() }()
	q := contracts.TransferRequest{SourceID: src.ID, TargetID: dst.ID, Action: "preview"}
	// call 验证后台任务的初始回执。
	call := func(req contracts.TransferRequest) contracts.TransferReport {
		t.Helper()
		rs, e := a.MovieTransfer(ctx, req, nil)
		must(e)
		return rs[0]
	}
	// wait 轮询终态，同时给扫描互斥锁留出释放时机。
	wait := func(id string) contracts.TransferReport {
		t.Helper()
		for i := 0; i < 1000; i++ {
			r := call(contracts.TransferRequest{Action: "status", JobID: id})
			if r.State != "running" && !a.scanning.Load() {
				return r
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("timeout")
		return contracts.TransferReport{}
	}
	if _, e = a.MovieTransfer(ctx, contracts.TransferRequest{Action: "preview", SourceID: src.ID, TargetID: nested.ID}, nil); !errors.Is(e, contracts.ErrDirectoryChanged) {
		t.Fatal("nested roots accepted")
	}
	preview := call(q)
	conflict := write(dst.Path, "old/ABC-103.mp4", "existing")
	start := q
	start.Action = "start"
	start.Token = preview.Token
	if _, e = a.MovieTransfer(ctx, start, nil); !errors.Is(e, contracts.ErrDirectoryChanged) {
		t.Fatal("stale preview accepted", e)
	}
	preview = call(q)
	if preview.Movies != 2 || preview.Videos != 3 || preview.Assets != 3 || len(preview.Issues) != 1 {
		t.Fatalf("preview: %+v", preview)
	}
	start.Token = preview.Token
	job := wait(call(start).ID)
	if job.Done != 2 || job.Failed != 0 || job.Backup == "" {
		t.Fatalf("result: %+v", job)
	}
	check, e := a.VerifyBackup(ctx, job.Backup)
	must(e)
	if !check.Valid {
		t.Fatal("backup invalid")
	}
	progress, e := store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, first.FileID), first.MovieID)
	must(e)
	if progress == nil || progress.FileID != first.FileID || progress.PositionSec != 35 {
		t.Fatalf("lost resume position: %+v", progress)
	}
	files, e := store.ListMovieFiles(ctx, first.MovieID, "ABC-101")
	must(e)
	if len(files) != 2 || files[0].ID != first.FileID || files[1].ID != second.FileID || !strings.HasPrefix(files[1].Location, job.Target) {
		t.Fatal(files)
	}
	rec, e := store.SubtitleRecord(ctx, "test")
	must(e)
	if rec.SourcePath != files[1].Location {
		t.Fatal(rec)
	}
	for _, name := range []string{"ABC-101/movie.nfo", "ABC-101/ABC-101-CD1.zh.srt", "ABC-101/sub/generated.srt", "ABC-101/ABC-101-CD1.mp4"} {
		for _, base := range []string{src.Path, job.Target} {
			_, e = os.Stat(filepath.Join(base, name))
			must(e)
		}
	}
	if _, e = os.Stat(filepath.Join(job.Target, "unrelated.mp4")); !os.IsNotExist(e) {
		t.Fatal("unregistered video copied")
	}
	data, e := os.ReadFile(conflict)
	must(e)
	if string(data) != "existing" {
		t.Fatal("overwrote conflict")
	}
	a.Close()
	a = newTestApp(t, store, cfg)
	old := filepath.Join(src.Path, "ABC-101/ABC-101-CD1.mp4")
	release, skip, e := store.BeginMovieFileScan(ctx, old)
	must(e)
	release()
	if !skip {
		t.Fatal("old copy imported")
	}
	if blocked, e := store.TransferProtected(ctx, files[0].Location); e != nil || blocked {
		t.Fatal("active target must remain scannable", e)
	}
	if fixed, e := store.TransferTarget(ctx, files[0].Location); e != nil || !fixed {
		t.Fatal("automatic organization would move the verified target", e)
	}
	if blocked, e := store.TransferProtected(ctx, filepath.Join(src.Path, "unrelated.mp4")); e != nil || blocked {
		t.Fatal("unregistered files must remain scannable", e)
	}
	// 模拟源视频已被隔离而进程未写回完成状态。重新复核必须先找回原视频。
	saved, e := store.LoadTransfer(ctx, job.ID)
	must(e)
	for i := range saved.Items {
		g := &saved.Items[i]
		for k := range g.Files {
			f := &g.Files[k]
			if f.Source != old {
				continue
			}
			f.Parked = filepath.Join("ABC-101", ".curated-clean-interrupted", "original")
			must(store.CheckpointTransfer(ctx, job.ID, g))
			parked := filepath.Join(src.Path, f.Parked)
			must(os.MkdirAll(filepath.Dir(parked), 0700))
			must(os.Rename(old, parked))
		}
	}
	review := contracts.TransferRequest{Action: "review", JobID: job.ID}
	r := wait(call(review).ID)
	_, e = os.Stat(old)
	must(e)
	if r.Eligible != 2 || r.Token == "" || len(r.Originals) != 3 {
		t.Fatalf("review: %+v", r)
	}
	clean := contracts.TransferRequest{Action: "clean", JobID: job.ID, Token: r.Token}
	summary := call(contracts.TransferRequest{Action: "status"})
	if summary.ID != job.ID || summary.Token != "" || summary.Originals != nil || summary.Eligible != r.Eligible {
		t.Fatalf("unexpected history summary: %+v", summary)
	}
	if _, e = a.MovieTransfer(ctx, clean, nil); e == nil {
		t.Fatal("unconfirmed deletion")
	}
	// 同一文件、同长度且修改时间不变也不能绕过清理前的完整内容复核。
	changedPath := filepath.Join(job.Target, "ABC-102.mp4")
	stat, e := os.Stat(changedPath)
	must(e)
	write(job.Target, "ABC-102.mp4", strings.Repeat("x", int(stat.Size())))
	must(os.Chtimes(changedPath, stat.ModTime(), stat.ModTime()))
	clean.Confirm = true
	result := wait(call(clean).ID)
	if result.Cleaned != 1 || result.Retained != 1 {
		t.Fatalf("cleanup: %+v", result)
	}
	if _, e = os.Stat(old); !os.IsNotExist(e) {
		t.Fatal("verified video not cleaned")
	}
	for _, name := range []string{"ABC-102.mp4", "ABC-103.mp4", "ABC-101/movie.nfo", "unrelated.mp4"} {
		_, e = os.Stat(filepath.Join(src.Path, name))
		must(e)
	}
	if _, e = a.MovieTransfer(ctx, clean, nil); e == nil {
		t.Fatal("replayed cleanup")
	}
	// 只发布文件不提交数据库，重启后须使用记录中的同一个目标完成切换。
	extra := root("another")
	v := register("ABC-104", "ABC-104.mp4")
	interrupted, e := a.planTransfer(ctx, contracts.TransferRequest{SourceID: src.ID, TargetID: extra.ID, Merge: true})
	must(e)
	interrupted.Report.ID = "interrupted"
	interrupted.Report.State = "running"
	interrupted.Report.Token = ""
	must(store.CreateTransfer(ctx, &interrupted))
	worker := transferWorker{app: a, ctx: ctx, job: &interrupted, buffer: make([]byte, 1024)}
	from, e := os.OpenRoot(src.Path)
	must(e)
	to, e := os.OpenRoot(extra.Path)
	must(e)
	var before string
	for i := range interrupted.Items {
		g := &interrupted.Items[i]
		if g.Movie == v.MovieID {
			must(worker.copyFile(from, to, g, &g.Files[0], 0))
			before = g.Files[0].To.OSFileID
		}
	}
	must(from.Close())
	must(to.Close())
	a.Close()
	a = newTestApp(t, store, cfg)
	interruptedReport := call(contracts.TransferRequest{Action: "status", JobID: "interrupted"})
	if interruptedReport.State != "paused" || interruptedReport.Problem != "interrupted" {
		t.Fatal(interruptedReport)
	}
	resume := contracts.TransferRequest{Action: "resume", JobID: "interrupted"}
	result = wait(call(resume).ID)
	if result.Failed != 0 || result.Done != result.Movies {
		t.Fatal(result)
	}
	got, e := store.ListMovieFiles(ctx, v.MovieID, "ABC-104")
	must(e)
	if len(got) != 1 || got[0].ID != v.FileID || got[0].Location != filepath.Join(extra.Path, "ABC-104.mp4") {
		t.Fatal(got)
	}
	id, e := transferIdentity(got[0].Location)
	must(e)
	if id.OSFileID != before {
		t.Fatal("resume replaced published file")
	}
	// 在首个视频开始读取前同步暂停、取消，不能依赖小文件复制耗时。
	register("ABC-105", "ABC-105.mp4")
	start.TargetID = extra.ID
	start.Action = "preview"
	start.Token = ""
	start.Token = call(start).Token
	start.Action = "start"
	for _, stop := range []string{"pause", "cancel"} {
		entered, proceed := make(chan struct{}), make(chan struct{})
		// 模拟仍在确认播放占用，确保停止请求和工作线程有确定的先后顺序。
		rs, err := a.MovieTransfer(ctx, start, func(string) bool {
			close(entered)
			<-proceed
			return false
		})
		must(err)
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			close(proceed)
			t.Fatal("worker did not reach source")
		}
		jobID := rs[0].ID
		locked := store.DeleteLibraryPath(ctx, extra.ID)
		_, err = a.MovieTransfer(ctx, contracts.TransferRequest{Action: stop, JobID: jobID}, nil)
		close(proceed)
		must(err)
		if !errors.Is(locked, contracts.ErrDirectoryChanged) {
			t.Fatal("root removal during transfer", locked)
		}
		r := wait(jobID)
		if r.Done != 0 || stop == "pause" && r.State != "paused" || stop == "cancel" && r.State != "cancelled" {
			t.Fatalf("%s: %+v", stop, r)
		}
		_, err = os.Stat(filepath.Join(src.Path, "ABC-105.mp4"))
		must(err)
		start = contracts.TransferRequest{Action: "resume", JobID: jobID}
	}
	if resumed := wait(call(start).ID); resumed.Done != 1 {
		t.Fatal(resumed)
	}
	for _, tc := range []struct {
		peer, body string
		status     int
	}{{"192.0.2.1:99", `{"action":"status"}`, 403}, {"127.0.0.1:99", `{"action":"status","path":"/tmp"}`, 400}, {"127.0.0.1:99", `{"action":"status"}`, 200}} {
		req := httptest.NewRequest("POST", "http://localhost/api/library/transfers", strings.NewReader(tc.body))
		req.RemoteAddr = tc.peer
		w := httptest.NewRecorder()
		a.HTTPHandler().ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
		}
	}
}
