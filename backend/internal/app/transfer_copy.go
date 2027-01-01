package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/storagehealth"
	"github.com/google/uuid"
	"github.com/shirou/gopsutil/v4/disk"
)

// transferWorker 将磁盘工作与请求生命周期隔离。暂停点在每次读取前。
type transferWorker struct {
	app    *App
	job    *storage.TransferJob
	ctx    context.Context
	busy   func(string) bool
	buffer []byte
}

// publish 发布不可变进度快照，避免轮询与后台写入共享可变结构。
func (w *transferWorker) publish(phase, path string, bytes int64) {
	rt := &w.app.transfers
	rt.mu.Lock()
	defer rt.mu.Unlock()
	r := w.job.Report
	r.Phase = phase
	r.Current = path
	r.Copied += bytes
	rt.live = r
}

// digest 从绑定的根内读取普通文件，完整遍历并校验读取前后的身份。
func (w *transferWorker) digest(root *os.Root, path string, expected storagehealth.FileIdentity, out io.Writer, phase string, offset int64) (string, error) {
	rel, ok := transferRelative(root.Name(), path)
	if !ok || !transferParents(root.Name(), path) {
		return "", contracts.ErrDirectoryChanged
	}
	before, e := transferIdentity(path)
	if e != nil || before != expected {
		return "", contracts.ErrDirectoryChanged
	}
	in, e := root.Open(rel)
	if e != nil {
		return "", e
	}
	defer in.Close()
	fi, e := in.Stat()
	if e != nil || !fi.Mode().IsRegular() {
		return "", contracts.ErrDirectoryChanged
	}
	onDisk, e := os.Lstat(path)
	if e != nil || !os.SameFile(fi, onDisk) {
		return "", contracts.ErrDirectoryChanged
	}
	h := sha256.New()
	writer := io.Writer(h)
	if out != nil {
		writer = io.MultiWriter(out, h)
	}
	var read int64
	var last time.Time
	for {
		if e = w.ctx.Err(); e != nil {
			return "", e
		}
		if time.Since(last) > 250*time.Millisecond {
			progress := offset
			if out != nil {
				progress += read
			}
			label := filepath.Base(path)
			if filepath.Ext(label) == ".part" {
				label = ""
			}
			w.publish(phase, label, progress)
			last = time.Now()
		}
		n, err := in.Read(w.buffer)
		if n > 0 {
			if _, e = writer.Write(w.buffer[:n]); e != nil {
				return "", e
			}
			read += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if now, e := transferIdentity(path); e != nil || now != expected || read != expected.Size {
		return "", contracts.ErrDirectoryChanged
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// matchesTransfer 确认路径仍属于清单记录的那一份文件。
func matchesTransfer(path string, id storagehealth.FileIdentity) bool {
	now, e := transferIdentity(path)
	return e == nil && now == id
}

// checkTransferDestination 用户确认后先用空文件验证目标卷能安全发布，避免整部复制后才发现不支持硬链接。
func checkTransferDestination(path string) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	name := ".curated-" + uuid.NewString() + ".part"
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	closeErr := file.Close()
	if err != nil {
		return err
	}
	// 只清理由本次检查创建且未被替换的文件。
	remove := func(rel string) error {
		current, e := root.Lstat(rel)
		if e != nil || !os.SameFile(info, current) {
			return contracts.ErrDirectoryChanged
		}
		return root.Remove(rel)
	}
	if closeErr != nil {
		_ = remove(name)
		return closeErr
	}
	link := name + ".link.part"
	if err = root.Link(name, link); err != nil {
		_ = remove(name)
		return err
	}
	return errors.Join(remove(link), remove(name))
}

// copyFile 在目标卷独占创建临时文件，持久化身份后使用禁止覆盖的硬链接发布。
func (w *transferWorker) copyFile(src, dst *os.Root, g *storage.TransferItem, f *storage.TransferFile, offset int64) error {
	ctx := w.ctx
	j := w.job
	rel, ok := transferRelative(dst.Name(), f.Target)
	if !ok || !transferParents(src.Name(), f.Source) || !transferParents(dst.Name(), f.Target) || !matchesTransfer(f.Source, f.From) {
		return contracts.ErrDirectoryChanged
	}
	if f.ID != "" && f.Partial != "" {
		hash, _, e := storagehealth.ComputePartialHash(f.Source)
		if e != nil || hash != f.Partial {
			return contracts.ErrDirectoryChanged
		}
	}
	if f.SHA != "" {
		// 发布后、切换前中断时，来源和目标都需再次通过完整校验。
		h, e := w.digest(src, f.Source, f.From, nil, "verify", offset)
		if e != nil || h != f.SHA {
			return contracts.ErrDirectoryChanged
		}
		path := f.Target
		if _, e = dst.Lstat(rel); os.IsNotExist(e) {
			path = filepath.Join(dst.Name(), f.Temp)
		}
		h, e = w.digest(dst, path, f.To, nil, "verify", offset+f.From.Size)
		if e != nil || h != f.SHA {
			return contracts.ErrDirectoryChanged
		}
	} else {
		if _, e := dst.Lstat(rel); !os.IsNotExist(e) {
			return os.ErrExist
		}
		// 中断的临时文件必须仍然是任务最初创建的对象。
		if f.Temp != "" {
			if filepath.Dir(f.Temp) != filepath.Dir(rel) || !strings.HasPrefix(filepath.Base(f.Temp), ".curated-") || filepath.Ext(f.Temp) != ".part" {
				return contracts.ErrDirectoryChanged
			}
			if _, err := dst.Lstat(f.Temp); !os.IsNotExist(err) {
				id, err := transferIdentity(filepath.Join(dst.Name(), f.Temp))
				if err != nil || id.OSFileID != f.TempID {
					return contracts.ErrDirectoryChanged
				}
				if err = dst.Remove(f.Temp); err != nil {
					return err
				}
			}
		}
		space, e := disk.UsageWithContext(ctx, dst.Name())
		if e != nil || space.Free < uint64(f.From.Size) {
			return errTransferSpace
		}
		if e = dst.MkdirAll(filepath.Dir(rel), 0755); e != nil {
			return e
		}
		temp := filepath.Join(filepath.Dir(rel), ".curated-"+uuid.NewString()+".part")
		path := filepath.Join(dst.Name(), temp)
		out, e := dst.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		own, e := out.Stat()
		if e != nil {
			out.Close()
			return e
		}
		// 只回收本进程独占创建、尚未写入检查点的临时文件。
		defer func() {
			if f.SHA == "" {
				if current, err := dst.Lstat(temp); err == nil && os.SameFile(own, current) {
					_ = dst.Remove(temp)
				}
			}
		}()
		created, e := transferIdentity(path)
		if e != nil {
			out.Close()
			return e
		}
		f.Temp = temp
		f.TempID = created.OSFileID
		if e = w.app.store.CheckpointTransfer(ctx, j.Report.ID, g); e != nil {
			out.Close()
			return e
		}
		h, e := w.digest(src, f.Source, f.From, out, "copy", offset)
		if e == nil {
			e = out.Sync()
		}
		closeErr := out.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		if f.Expected != "" && h != f.Expected {
			return contracts.ErrDirectoryChanged
		}
		current, e := dst.Lstat(temp)
		if e != nil || !os.SameFile(own, current) {
			return contracts.ErrDirectoryChanged
		}
		id, e := transferIdentity(path)
		if e != nil || id.Size != f.From.Size {
			return contracts.ErrDirectoryChanged
		}
		verify, e := w.digest(dst, path, id, nil, "verify", offset+id.Size)
		if e != nil || verify != h {
			return contracts.ErrDirectoryChanged
		}
		if !matchesTransfer(f.Source, f.From) {
			return contracts.ErrDirectoryChanged
		}
		f.SHA = h
		f.To = id
		f.Temp = temp
		if e = w.app.store.CheckpointTransfer(ctx, j.Report.ID, g); e != nil {
			f.SHA = ""
			f.To = storagehealth.FileIdentity{}
			f.Temp = ""
			return e
		}
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if _, e := dst.Lstat(rel); os.IsNotExist(e) {
		if !matchesTransfer(filepath.Join(dst.Name(), f.Temp), f.To) {
			return contracts.ErrDirectoryChanged
		}
		finish := w.app.TrackImportFile("scan.library", f.Target)
		e = dst.Link(f.Temp, rel)
		finish(e == nil)
		if e != nil {
			return e
		}
	}
	if !matchesTransfer(f.Target, f.To) {
		return contracts.ErrDirectoryChanged
	}
	if matchesTransfer(filepath.Join(dst.Name(), f.Temp), f.To) {
		if e := dst.Remove(f.Temp); e != nil {
			return e
		}
	}
	return nil
}

var errTransferSpace = errors.New("insufficient transfer space")

// process 校验一部影片的全部分片和附件，最后一次核验成功才切换位置。
func (w *transferWorker) process(g *storage.TransferItem, action string) error {
	j := w.job
	ctx := w.ctx
	if e := w.app.transferRoots(ctx, j); e != nil {
		return e
	}
	src, e := os.OpenRoot(j.Report.Source)
	if e != nil {
		return e
	}
	defer src.Close()
	dst, e := os.OpenRoot(j.Root)
	if e != nil {
		return e
	}
	defer dst.Close()
	var offset int64
	for i := range g.Files {
		f := &g.Files[i]
		g.ProblemPath = f.Source
		rel, ok := transferRelative(src.Name(), f.Source)
		if !ok || f.Target != filepath.Join(j.Report.Target, rel) || !transferParents(src.Name(), f.Source) || !transferParents(dst.Name(), f.Target) {
			return contracts.ErrDirectoryChanged
		}
		if f.ID != "" && (w.app.UsesMovieSource(f.Source) || w.busy != nil && w.busy(f.Source)) {
			return storage.ErrFileTrashBusy
		}
		// 隔离后退出，复核时只恢复原位置，绝不继续上次的删除授权。
		if f.Parked != "" && !f.Removed {
			if filepath.Dir(filepath.Dir(f.Parked)) != filepath.Dir(rel) || filepath.Base(f.Parked) != "original" || !strings.HasPrefix(filepath.Base(filepath.Dir(f.Parked)), ".curated-clean-") {
				return contracts.ErrDirectoryChanged
			}
			parked := filepath.Join(src.Name(), f.Parked)
			if _, err := src.Lstat(f.Parked); !os.IsNotExist(err) {
				g.ProblemPath = parked
				if !matchesTransfer(parked, f.From) || !transferParents(src.Name(), parked) || src.Link(f.Parked, rel) != nil {
					return contracts.ErrDirectoryChanged
				}
				if matchesTransfer(f.Source, f.From) {
					_ = src.Remove(f.Parked)
					_ = src.Remove(filepath.Dir(f.Parked))
				}
			}
			f.Parked = ""
		}
		if action == "copy" {
			if e = w.copyFile(src, dst, g, f, offset); e != nil {
				return e
			}
			offset += f.From.Size
		} else if !f.Removed {
			if f.SHA == "" {
				return contracts.ErrDirectoryChanged
			}
			from, e := w.digest(src, f.Source, f.From, nil, "recheck", 0)
			if e != nil || from != f.SHA {
				return contracts.ErrDirectoryChanged
			}
			to, e := w.digest(dst, f.Target, f.To, nil, "recheck", 0)
			if e != nil || to != f.SHA {
				return contracts.ErrDirectoryChanged
			}
		}
	}
	if e = w.app.transferRoots(ctx, j); e != nil {
		return e
	}
	for _, f := range g.Files {
		if !matchesTransfer(f.Target, f.To) || !f.Removed && !matchesTransfer(f.Source, f.From) {
			return contracts.ErrDirectoryChanged
		}
	}
	g.ProblemPath = ""
	if action == "copy" {
		return w.app.store.CommitTransfer(ctx, j, g)
	}
	if action == "review" {
		return w.app.store.CheckTransferCleanup(ctx, j, g, nil)
	}
	// 只删除已登记的视频，未登记附件即便已复制也保留在源盘。
	for i := range g.Files {
		f := &g.Files[i]
		if f.ID == "" || f.Removed {
			continue
		}
		g.ProblemPath = f.Source
		if e = ctx.Err(); e != nil {
			return e
		}
		rel, ok := transferRelative(src.Name(), f.Source)
		if !ok {
			return contracts.ErrDirectoryChanged
		}
		stage := filepath.Join(filepath.Dir(rel), ".curated-clean-"+uuid.NewString())
		parked := filepath.Join(stage, "original")
		f.Parked = parked
		if e = w.app.store.CheckpointTransfer(ctx, j.Report.ID, g); e != nil {
			return e
		}
		// 单文件核验和移除之间禁止库内重绑，绝不递归处理目录。
		e = w.app.store.CheckTransferCleanup(ctx, j, g, func() error {
			if ctx.Err() != nil || !transferParents(src.Name(), f.Source) || !transferParents(dst.Name(), f.Target) || !matchesTransfer(f.Source, f.From) || !matchesTransfer(f.Target, f.To) || w.app.UsesMovieSource(f.Source) || w.busy != nil && w.busy(f.Source) {
				return contracts.ErrDirectoryChanged
			}
			// 独占目录隔离后再次核对文件身份。
			if err := src.Mkdir(stage, 0700); err != nil {
				return err
			}

			if err := src.Rename(rel, parked); err != nil {
				_ = src.Remove(stage)
				return err
			}
			if !matchesTransfer(filepath.Join(src.Name(), parked), f.From) || !matchesTransfer(f.Target, f.To) || src.Remove(parked) != nil {
				if src.Link(parked, rel) == nil {
					_ = src.Remove(parked)
					_ = src.Remove(stage)
				} else {
					g.ProblemPath = filepath.Join(src.Name(), parked)
				}
				return contracts.ErrDirectoryChanged
			}
			_ = src.Remove(stage)
			f.Removed = true
			f.Parked = ""
			return nil
		})
		if e != nil {
			return e
		}
	}
	g.ProblemPath = ""
	return nil
}
