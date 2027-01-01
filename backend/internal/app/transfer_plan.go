package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/storagehealth"
	"github.com/shirou/gopsutil/v4/disk"
)

// transferRelative 只接受所在库根下未经路径折叠的本地路径。
func transferRelative(root, path string) (string, bool) {
	rel, e := filepath.Rel(root, path)
	return rel, e == nil && filepath.IsLocal(rel) && path == filepath.Clean(path)
}

// transferVolume 除已登记卷外，还核对实际挂载点及目录身份，避免重启后认错磁盘。
func (a *App) transferVolume(ctx context.Context, id, path string) (string, error) {
	p, e := a.store.GetLibraryPath(ctx, id)
	if e != nil || p.Path != path || !filepath.IsAbs(path) {
		return "", contracts.ErrDirectoryChanged
	}
	st, e := os.Lstat(path)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", contracts.ErrDirectoryChanged
	}
	v, e := a.storageHealth.InspectPath(ctx, p)
	if e != nil || !v.CanRescan || v.CurrentVolumeID == "" {
		return "", contracts.ErrDirectoryChanged
	}
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil {
		return "", e
	}
	dir, e := os.Stat(resolved)
	if e != nil || !os.SameFile(st, dir) {
		return "", contracts.ErrDirectoryChanged
	}
	identity, e := storagehealth.ReadFileIdentity(path)
	if e != nil || identity.OSFileID == "" {
		return "", contracts.ErrDirectoryChanged
	}
	return v.CurrentVolumeID + "|" + resolved + "|" + identity.OSFileID, nil
}

// transferRoots 确认当前目录未移除、未换盘、也没有变成另一条链接。
func (a *App) transferRoots(ctx context.Context, j *storage.TransferJob) error {
	from, e := a.transferVolume(ctx, j.Report.SourceID, j.Report.Source)
	if e != nil || from != j.FromVolume {
		return contracts.ErrDirectoryChanged
	}
	to, e := a.transferVolume(ctx, j.Report.TargetID, j.Root)
	if e != nil || to != j.ToVolume {
		return contracts.ErrDirectoryChanged
	}
	return nil
}

// transferParents 禁止经过目录链接、挂载点或普通文件，允许尚未创建的目标子目录。
func transferParents(root, path string) bool {
	rel, ok := transferRelative(root, path)
	if !ok || rel == "." {
		return false
	}
	base, e := storagehealth.NewDefaultProbe().Probe(context.Background(), root)
	if e != nil || base.VolumeID == "" {
		return false
	}
	parent := root
	for _, part := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
		if part == "." {
			continue
		}
		parent = filepath.Join(parent, part)
		st, e := os.Lstat(parent)
		if os.IsNotExist(e) {
			return true
		}
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return false
		}
		probe, e := storagehealth.NewDefaultProbe().Probe(context.Background(), parent)
		if e != nil || probe.VolumeID != base.VolumeID {
			return false
		}
	}
	return true
}

// transferIdentity 不接受链接、设备、空视频或不能追踪文件身份的卷。
func transferIdentity(path string) (storagehealth.FileIdentity, error) {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() {
		return storagehealth.FileIdentity{}, contracts.ErrDirectoryChanged
	}
	f, e := storagehealth.ReadFileIdentity(path)
	if e != nil || f.OSFileID == "" {
		return f, contracts.ErrDirectoryChanged
	}
	return f, nil
}

// transferFolder 优先采用用户设置的目录标题，不允许标题中有路径或设备名。
func transferFolder(p contracts.LibraryPathDTO) string {
	name := strings.TrimSpace(p.Title)
	if name == "" || name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/:"+string(rune(92))) || strings.HasSuffix(name, ".") {
		name = filepath.Base(p.Path)
	}
	return name
}

// planTransfer 按影片形成可复验清单。卷可用空间随系统变化，独立于清单摘要验证。
func (a *App) planTransfer(ctx context.Context, q contracts.TransferRequest) (storage.TransferJob, error) {
	var j storage.TransferJob
	src, e := a.store.GetLibraryPath(ctx, q.SourceID)
	if e != nil {
		return j, e
	}
	dst, e := a.store.GetLibraryPath(ctx, q.TargetID)
	if e != nil {
		return j, e
	}
	j.Root = dst.Path
	r := &j.Report
	r.State = "preview"
	r.SourceID = src.ID
	r.TargetID = dst.ID
	r.Source = src.Path
	r.Target = dst.Path
	r.Merge = q.Merge
	if j.FromVolume, e = a.transferVolume(ctx, src.ID, src.Path); e != nil {
		return j, e
	}
	if j.ToVolume, e = a.transferVolume(ctx, dst.ID, dst.Path); e != nil {
		return j, e
	}
	sr, _ := filepath.EvalSymlinks(src.Path)
	dr, _ := filepath.EvalSymlinks(dst.Path)
	_, inside := transferRelative(sr, dr)
	_, outside := transferRelative(dr, sr)
	si, se := os.Stat(sr)
	di, de := os.Stat(dr)
	if se != nil || de != nil || inside || outside || os.SameFile(si, di) {
		return j, contracts.ErrDirectoryChanged
	}
	if !q.Merge {
		folder := transferFolder(src)
		if !filepath.IsLocal(folder) || folder == "." || filepath.Base(folder) != folder {
			return j, contracts.ErrDirectoryChanged
		}
		r.Target = filepath.Join(dst.Path, folder)
	}
	if j.Items, e = a.store.TransferSources(ctx, src.Path); e != nil {
		return j, e
	}
	subs, e := a.store.ListSubtitleRecords(ctx, "")
	if e != nil {
		return j, e
	}
	byFile := map[string][]storage.SubtitleRecord{}
	for _, sub := range subs {
		byFile[sub.Job.FileID] = append(byFile[sub.Job.FileID], sub)
	}
	claimed := map[string]int{}
	directories := map[string][]os.DirEntry{}
	for i := range j.Items {
		if e = ctx.Err(); e != nil {
			return j, e
		}
		g := &j.Items[i]
		if g.State == "skipped" {
			continue
		}
		if e = a.planTransferItem(ctx, &j, g, byFile, directories); e != nil {
			return j, e
		}
		for _, f := range g.Files {
			key := strings.ToLower(f.Target)
			if key == "" {
				continue
			}
			if other, exists := claimed[key]; exists && other != i {
				skipTransfer(&j.Items[other], "shared", f.Source)
				skipTransfer(g, "shared", f.Source)
			} else {
				claimed[key] = i
			}
		}
	}
	for _, g := range j.Items {
		if g.State != "ready" {
			continue
		}
		r.Movies++
		for _, f := range g.Files {
			r.Bytes += f.From.Size
			if f.ID == "" {
				r.Assets++
			} else {
				r.Videos++
			}
		}
	}
	h := sha256.New()
	if e = json.NewEncoder(h).Encode([]any{r, j.FromVolume, j.ToVolume, j.Items}); e != nil {
		return j, e
	}
	r.Token = fmt.Sprintf("%x", h.Sum(nil))
	usage, e := disk.UsageWithContext(ctx, dst.Path)
	if e != nil || usage.Total == 0 {
		return j, contracts.ErrDirectoryChanged
	}
	r.Total = usage.Total
	r.Free = usage.Free
	if uint64(r.Bytes) > r.Free {
		r.Problem = "space"
	}
	summarizeTransfer(&j)
	return j, nil
}

// skipTransfer 整组跳过，以免一部影片的必要附件或分片被遗漏。
func skipTransfer(g *storage.TransferItem, reason, path string) {
	g.State = "skipped"
	g.Reason = reason
	g.ProblemPath = path
}

// planTransferItem 只复制明确归属的附件。未登记的其他视频与用户文件不递归带走。
func (a *App) planTransferItem(ctx context.Context, j *storage.TransferJob, g *storage.TransferItem, subs map[string][]storage.SubtitleRecord, dirs map[string][]os.DirEntry) error {
	seen := map[string]int{}
	// add 将多个分片共用的附件归并为一项。
	add := func(path, hash string) {
		if i, ok := seen[path]; ok {
			if hash != "" {
				g.Files[i].Expected = hash
			}
			return
		}
		seen[path] = len(g.Files)
		g.Files = append(g.Files, storage.TransferFile{Source: path, Expected: hash})
	}
	for i, f := range g.Files {
		seen[f.Source] = i
	}
	for _, f := range g.Files {
		if !contracts.IsSupportedVideoExtension(filepath.Ext(f.Source)) || !transferParents(j.Report.Source, f.Source) {
			skipTransfer(g, "unsafe", f.Source)
			return nil
		}
		dir := filepath.Dir(f.Source)
		stem := strings.TrimSuffix(filepath.Base(f.Source), filepath.Ext(f.Source))
		for _, sub := range subs[f.ID] {
			if sub.Job.State == "running" || sub.Job.State == "queued" {
				skipTransfer(g, "busy", f.Source)
				return nil
			}
			if sub.Job.State != "completed" {
				continue
			}
			if sub.SourcePath != f.Source {
				skipTransfer(g, "changed", f.Source)
				return nil
			}
			for _, asset := range sub.Job.Assets {
				if !filepath.IsLocal(asset.Name) || filepath.Base(asset.Name) != asset.Name || asset.Hash == "" {
					skipTransfer(g, "unsafe", f.Source)
					return nil
				}
				add(filepath.Join(dir, "sub", asset.Name), asset.Hash)
			}
		}
		entries, cached := dirs[dir]
		if !cached {
			all, e := os.ReadDir(dir)
			if e != nil {
				skipTransfer(g, "missing", f.Source)
				return nil
			}
			for _, item := range all {
				if !item.IsDir() && !contracts.IsSupportedVideoExtension(filepath.Ext(item.Name())) {
					entries = append(entries, item)
				}
			}
			dirs[dir] = entries
		}
		for _, entry := range entries {
			name := entry.Name()
			ext := strings.ToLower(filepath.Ext(name))
			base := strings.TrimSuffix(name, filepath.Ext(name))
			owned := strings.EqualFold(base, stem) || strings.EqualFold(base, g.Code)
			switch ext {
			case ".srt", ".vtt", ".ass", ".ssa", ".sub", ".idx", ".sup":
				owned = owned || strings.HasPrefix(strings.ToLower(base), strings.ToLower(stem)+".")
			case ".nfo":
				owned = owned || strings.EqualFold(name, "movie.nfo") && strings.EqualFold(filepath.Base(dir), g.Code)
			case ".jpg", ".jpeg", ".png", ".webp":
				owned = owned || strings.EqualFold(filepath.Base(dir), g.Code) && (base == "poster" || base == "cover" || base == "fanart" || base == "thumb")
			default:
				continue
			}
			if owned {
				add(filepath.Join(dir, name), "")
			}
		}
	}
	art, e := a.store.TransferArt(ctx, g.Movie)
	if e != nil {
		return e
	}
	for _, path := range art {
		if _, ok := transferRelative(j.Report.Source, path); ok {
			add(path, "")
		}
	}
	for i := range g.Files {
		f := &g.Files[i]
		rel, ok := transferRelative(j.Report.Source, f.Source)
		if !ok || !transferParents(j.Report.Source, f.Source) {
			skipTransfer(g, "unsafe", f.Source)
			break
		}
		f.Target = filepath.Join(j.Report.Target, rel)
		id, e := transferIdentity(f.Source)
		if e != nil {
			skipTransfer(g, "missing", f.Source)
			break
		}
		old := f.From
		if f.ID != "" && (id.Size <= 0 || old.OSFileID != "" && id.OSFileID != old.OSFileID || old.Size != 0 && id.Size != old.Size || old.MtimeNS != 0 && old.MtimeNS != id.MtimeNS) {
			skipTransfer(g, "changed", f.Source)
			break
		}
		f.From = id
		if !transferParents(j.Root, f.Target) {
			skipTransfer(g, "unsafe", f.Target)
			break
		}
		reserved, e := a.store.RepairPathReserved(ctx, f.Target)
		if e != nil {
			return e
		}
		if _, e = os.Lstat(f.Target); reserved || !errors.Is(e, os.ErrNotExist) {
			skipTransfer(g, "conflict", f.Target)
			break
		}
	}
	return nil
}
