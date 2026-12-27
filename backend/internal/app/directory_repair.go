package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scanner"
	"curated-backend/internal/storage"
	"curated-backend/internal/storagehealth"
)

type directoryMove struct {
	Item     contracts.DirectoryRepairItem
	File     storage.RepairFile
	Identity storagehealth.FileIdentity
	Images   []string
}

// RepairDirectory only accepts a configured root ID. Apply repeats discovery and
// compares the full plan, including file identities, before touching any video.
func (a *App) RepairDirectory(ctx context.Context, pathID string, req contracts.DirectoryRepairRequest) (contracts.DirectoryRepairReport, error) {
	report := contracts.DirectoryRepairReport{Items: []contracts.DirectoryRepairItem{}}
	if !a.scanning.CompareAndSwap(false, true) {
		return report, contracts.ErrScanAlreadyRunning
	}
	defer a.releaseScan("scan.library")
	p, err := a.store.GetLibraryPath(ctx, pathID)
	if err != nil {
		return report, err
	}
	status, err := a.storageHealth.InspectPath(ctx, p)
	if err != nil || !status.CanRescan || !filepath.IsAbs(p.Path) {
		return report, contracts.ErrDirectoryChanged
	}
	root, err := os.OpenRoot(p.Path)
	if err != nil {
		return report, contracts.ErrDirectoryChanged
	}
	defer root.Close()
	entries, err := os.ReadDir(p.Path)
	if err != nil {
		return report, err
	}
	var moves []directoryMove
	reserved := map[string]bool{}
	plannedArt := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !contracts.IsSupportedVideoExtension(filepath.Ext(entry.Name())) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return report, err
		}
		move, err := a.planDirectoryMove(ctx, root, entry.Name(), reserved)
		if err != nil {
			return report, err
		}
		if move.Item.Status == "ready" && !plannedArt[move.File.MovieID] {
			move.planImages(root, filepath.Dir(move.Item.Target))
			plannedArt[move.File.MovieID] = true
		}
		moves = append(moves, move)
	}
	archived, err := a.store.ArchivedRepairFiles(ctx, p.Path)
	if err != nil {
		return report, err
	}
	for _, f := range archived {
		if plannedArt[f.MovieID] {
			continue
		}
		m := directoryMove{File: f, Item: contracts.DirectoryRepairItem{Source: f.Code, Status: "blocked"}}
		if st, err := root.Lstat(f.Code); err == nil && st.IsDir() {
			if v, e := root.Lstat(filepath.Join(f.Code, filepath.Base(f.Location))); e == nil && v.Mode().IsRegular() {
				m.planImages(root, f.Code)
				if m.Item.Images > 0 {
					m.Item.Status = "relink"
				}
			}
		}
		moves = append(moves, m)
	}
	hash := sha256.New()
	if err := json.NewEncoder(hash).Encode([]any{p.ID, p.Path, status.CurrentVolumeID, moves}); err != nil {
		return report, err
	}
	report.PreviewID = fmt.Sprintf("%x", hash.Sum(nil))
	if req.Action == "apply" && req.PreviewID != report.PreviewID {
		return contracts.DirectoryRepairReport{}, contracts.ErrDirectoryChanged
	}
	for _, m := range moves {
		item := m.Item
		if req.Action == "apply" && item.Status == "ready" {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			item = a.applyDirectoryMove(ctx, root, m)
		} else if req.Action == "apply" && item.Status == "relink" {
			item.Status = "linked"
			if !matchesRepairNFO(root, m.File.Code) || a.store.RepairArchivedImages(ctx, p.Path, m.File, m.Images) != nil {
				item.Status = "failed"
			}
		}
		report.Items = append(report.Items, item)
	}
	return report, nil
}

func (a *App) planDirectoryMove(ctx context.Context, root *os.Root, name string, reserved map[string]bool) (directoryMove, error) {
	m := directoryMove{Item: contracts.DirectoryRepairItem{Source: name, Status: "blocked"}}
	code := scanner.ExtractNumber(name)
	if code == "" {
		m.Item.Status = "unknown"
		return m, nil
	}
	if !filepath.IsLocal(code) || filepath.Base(code) != code || strings.EqualFold(filepath.Base(root.Name()), code) {
		return m, nil
	}
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return m, nil
	}
	dir, e := root.Lstat(code)
	if e == nil && !dir.IsDir() || e != nil && !errors.Is(e, os.ErrNotExist) {
		return m, nil
	}
	src := filepath.Join(root.Name(), name)
	m.Identity, err = storagehealth.ReadFileIdentity(src)
	if err != nil || m.Identity.OSFileID == "" {
		return m, nil
	}
	m.File, err = a.store.InspectRepairFile(ctx, src, code)
	if err != nil {
		return m, err
	}
	old := m.File.Identity
	if m.File.Blocked || old.Size != 0 && old.Size != m.Identity.Size || old.MtimeNS != 0 && old.MtimeNS != m.Identity.MtimeNS || old.OSFileID != "" && old.OSFileID != m.Identity.OSFileID {
		return m, nil
	}

	ext := filepath.Ext(name)
	for n := 1; n <= 10000; n++ {
		dest := filepath.Join(code, name)
		if n > 1 {
			dest = filepath.Join(code, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext))
		}
		if reserved[strings.ToLower(dest)] {
			continue
		}
		if existing, e := root.Lstat(dest); e == nil {
			if os.SameFile(existing, st) {
				return m, nil
			}
			continue
		} else if !errors.Is(e, os.ErrNotExist) {
			return m, nil
		}
		taken, e := a.store.RepairPathReserved(ctx, filepath.Join(root.Name(), dest))
		if e != nil {
			return m, e
		}
		if taken {
			continue
		}
		reserved[strings.ToLower(dest)] = true
		m.Item.Target = dest
		m.Item.Status = "ready"
		break
	}
	return m, nil
}

func (m *directoryMove) planImages(root *os.Root, code string) {
	if len(m.File.Images) > 0 && matchesRepairNFO(root, code) {
		for _, img := range m.File.Images {
			if info, err := root.Lstat(filepath.Join(code, img)); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
				m.Images = append(m.Images, img)
			}
		}
	}
	m.Item.Images = len(m.Images)
	m.Item.Unresolved = len(m.File.Images) - len(m.Images)
}

// Root-level art may be shared by multiple titles. Only relink existing art
// beside a matching Curated NFO, never copy shared files into a movie folder.
func matchesRepairNFO(root *os.Root, code string) bool {
	name := filepath.Join(code, "movie.nfo")
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	var nfo struct {
		Code string `xml:"originaltitle"`
	}
	return xml.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&nfo) == nil && strings.EqualFold(nfo.Code, code)
}

func (a *App) applyDirectoryMove(ctx context.Context, root *os.Root, m directoryMove) contracts.DirectoryRepairItem {
	item := m.Item
	item.Status = "failed"
	src, dst := filepath.Join(root.Name(), item.Source), filepath.Join(root.Name(), item.Target)
	code := filepath.Dir(item.Target)
	release, skip, err := a.store.BeginMovieFileScan(ctx, src)
	if err != nil {
		return item
	}
	defer release()
	if skip {
		return item
	}
	if err := root.Mkdir(code, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return item
	}
	if dir, err := root.Lstat(code); err != nil || !dir.IsDir() {
		return item
	}
	if info, err := root.Lstat(item.Source); err != nil || !info.Mode().IsRegular() {
		return item
	}
	if id, err := storagehealth.ReadFileIdentity(src); err != nil || id != m.Identity {
		return item
	}
	published := a.TrackImportFile("scan.library", dst)
	defer func() { published(item.Status != "failed") }()
	// Publish without overwriting. Keep the original until SQLite has committed.
	if err := root.Link(item.Source, item.Target); err != nil {
		return item
	}
	removeIfSame := func(name string) bool {
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
		id, err := storagehealth.ReadFileIdentity(filepath.Join(root.Name(), name))
		return err == nil && id == m.Identity && root.Remove(name) == nil
	}
	if id, err := storagehealth.ReadFileIdentity(dst); err != nil || id != m.Identity {
		return item
	}
	if err := a.store.CommitRepairFile(ctx, m.File, src, dst, code, m.Identity, m.Images); err != nil {
		removeIfSame(item.Target)
		return item
	}
	item.Status = "moved"
	if !removeIfSame(item.Source) {
		item.Status = "retained"
	}
	if a.subtitles != nil {
		item.SubtitleWarning = a.subtitles.RelocateAssets(context.WithoutCancel(ctx), src, dst) != nil
	}
	return item
}
