// Package portable exports self-contained library snapshots alongside removable media.
package portable

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"curated-backend/internal/backup"
	"curated-backend/internal/config"
	"curated-backend/internal/diskutil"
	"curated-backend/internal/pathmigration"
	"curated-backend/internal/storage"
)

const catalogFile = "curated-migration.json"
const snapshotFile = "catalog.curated-backup"
const packageVersion = 1
const manifestLimit = 128 << 20

type Root struct {
	Key   string `json:"key"`
	Path  string `json:"path"`
	Files int    `json:"files"`
}
type Asset struct {
	Ref      storage.PortablePath `json:"ref"`
	Root     string               `json:"root,omitempty"`
	Relative string               `json:"relative,omitempty"`
	Hash     string               `json:"hash,omitempty"`
	Size     int64                `json:"size"`
	Revision string               `json:"revision,omitempty"`
	Missing  bool                 `json:"missing,omitempty"`
}
type Summary struct {
	ID              string   `json:"id"`
	Created         string   `json:"created"`
	Roots           []Root   `json:"roots"`
	Movies          int      `json:"movies"`
	Parts           int      `json:"parts"`
	MediaBytes      int64    `json:"mediaBytes"`
	ExtraFiles      int      `json:"extraFiles"`
	ExtraExamples   []string `json:"extraExamples"`
	ExtraBytes      int64    `json:"extraBytes"`
	Missing         int      `json:"missing"`
	MissingExamples []string `json:"missingExamples"`
	Package         string   `json:"package,omitempty"`
}
type Manifest struct {
	Version int `json:"version"`
	Summary
	DatabaseHash string         `json:"databaseHash"`
	Assets       []Asset        `json:"assets"`
	Subtitles    []Sidecar      `json:"subtitles,omitempty"`
	Settings     map[string]any `json:"settings"`
}

// collectRoots builds stable keys from stored root identities, including optional book libraries.
func collectRoots(refs []storage.PortablePath) []Root {
	out := []Root{}
	for _, r := range refs {
		if isRoot(r.Table) {
			out = append(out, Root{Key: r.Table + "/" + r.ID, Path: r.Path})
		}
	}
	return out
}
func isRoot(table string) bool { return strings.HasSuffix(table, "library_paths") }
func media(table string) bool {
	return table == "movie_files" || table == "comic_books" || table == "photo_books"
}

// sameDomain keeps a shared on-disk folder bound to the root its playback or reader uses.
func sameDomain(table, key string) bool {
	switch table {
	case "comic_books":
		return strings.HasPrefix(key, "comic_library_paths/")
	case "photo_books":
		return strings.HasPrefix(key, "photo_library_paths/")
	default:
		return strings.HasPrefix(key, "library_paths/")
	}
}

// relative checks whole path components on the source host.
func relative(root, path string) (string, bool) {
	if root == "" || !filepath.IsAbs(path) {
		return "", false
	}
	v, err := filepath.Rel(root, path)
	return filepath.ToSlash(v), err == nil && filepath.IsLocal(v)
}

// inventory records on-disk files once and optionally copies referenced cache assets into the staging package.
func inventory(ctx context.Context, store *storage.SQLiteStore, cfg config.Config, stage string) (Manifest, error) {
	refs, err := store.PortablePaths(ctx)
	if err != nil {
		return Manifest{}, err
	}
	if cfg.CacheDir != "" {
		cfg.CacheDir, err = filepath.Abs(cfg.CacheDir)
		if err != nil {
			return Manifest{}, err
		}
	}
	movies, err := store.PortableMovieCount(ctx)
	if err != nil {
		return Manifest{}, err
	}
	m := Manifest{Version: packageVersion, Summary: Summary{Roots: collectRoots(refs), Movies: movies}}
	seen := map[string]bool{}
	for i, r := range refs {
		progress(ctx, "inventory", i, len(refs))
		if err := ctx.Err(); err != nil {
			return m, err
		}

		if r.Table == "movie_files" {
			m.Parts++
		}
		if isRoot(r.Table) {
			continue
		}
		a := Asset{Ref: r}
		best := -1
		for i, root := range m.Roots {
			if !sameDomain(r.Table, root.Key) {
				continue
			}
			if rel, ok := pathmigration.Relative(root.Path, r.Path); ok && (best < 0 || len(root.Path) > len(m.Roots[best].Path)) {
				best = i
				a.Root = root.Key
				a.Relative = rel
			}
		}
		var location, base string
		if best >= 0 {
			base = m.Roots[best].Path
			location = filepath.FromSlash(a.Relative)
			if media(r.Table) {
				m.Roots[best].Files++
			}
		}
		if r.Table == "curated_frame_motions" {
			base = filepath.Join(cfg.CacheDir, "curated-frame-motions")
			if filepath.IsLocal(r.Path) && filepath.Base(r.Path) == r.Path {
				location = r.Path
			}
		}
		if best < 0 && (r.Table == "actors" || r.Table == "media_assets") {
			abs, e := filepath.Abs(r.Path)
			if e == nil {
				if rel, ok := relative(cfg.CacheDir, abs); ok {
					base = cfg.CacheDir
					location = filepath.FromSlash(rel)
				}
			}
		}
		if location != "" {
			a.Size, a.Hash, err = inventoryFile(ctx, base, location, best >= 0, stage)
		} else {
			err = fs.ErrNotExist
		}
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return m, fmt.Errorf("read %s: %w", r.Path, err)
			}
			a.Missing = true
			if r.Table != "movies" {
				m.Missing++
				if len(m.MissingExamples) < 50 {
					m.MissingExamples = append(m.MissingExamples, r.Path)
				}
			}
		} else if media(r.Table) {
			if r.Table == "movie_files" {
				a.Revision, err = fileRevision(base, location)
				if err != nil {
					return m, err
				}
			}
			m.MediaBytes += a.Size
		} else if best < 0 && !seen[a.Hash] {
			m.ExtraFiles++
			if len(m.ExtraExamples) < 50 {
				m.ExtraExamples = append(m.ExtraExamples, r.Path)
			}
			m.ExtraBytes += a.Size
			seen[a.Hash] = true
		}
		m.Assets = append(m.Assets, a)
	}
	err = collectSubtitles(ctx, store, &m)
	return m, err
}

// inventoryFile samples on-disk media, and streams off-disk assets to content-addressed blobs when exporting.
func inventoryFile(ctx context.Context, base, rel string, onDisk bool, stage string) (int64, string, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return 0, "", err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	if !st.Mode().IsRegular() {
		return 0, "", fmt.Errorf("expected regular file: %s", rel)
	}
	hash := sha256.New()
	if onDisk {
		const block = 4096
		if _, err = io.Copy(hash, io.LimitReader(f, block)); err != nil {
			return 0, "", err
		}
		if st.Size() > block {
			if _, err = io.Copy(hash, io.NewSectionReader(f, max(block, st.Size()-block), block)); err != nil {
				return 0, "", err
			}
		}
		return st.Size(), hex.EncodeToString(hash.Sum(nil)), ctx.Err()
	}
	var w io.Writer = hash
	var tmp *os.File
	if stage != "" {
		tmp, err = os.CreateTemp(stage, ".asset-*")
		if err != nil {
			return 0, "", err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		w = io.MultiWriter(hash, tmp)
	}
	size, err := io.Copy(w, f)
	if err != nil {
		return 0, "", err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	end, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	if size != st.Size() || end.Size() != st.Size() || !end.ModTime().Equal(st.ModTime()) {
		return 0, "", errors.New("asset changed during export")
	}
	if tmp != nil {
		if err = tmp.Close(); err != nil {
			return 0, "", err
		}
		target := filepath.Join(stage, sum)
		if _, err = os.Stat(target); errors.Is(err, fs.ErrNotExist) {
			if err = os.Rename(tmp.Name(), target); err != nil {
				return 0, "", err
			}
		} else if err != nil {
			return 0, "", err
		}
	}
	return size, sum, ctx.Err()
}

// Preview inventories the library without writing a package.
func Preview(ctx context.Context, store *storage.SQLiteStore, cfg config.Config) (Summary, error) {
	m, err := inventory(ctx, store, cfg, "")
	return m.Summary, err
}

// Export prepares a private directory and publishes it only after the snapshot and assets are complete.
func Export(ctx context.Context, store *storage.SQLiteStore, cfg config.Config, directory string) (Summary, error) {
	var m Manifest
	if !filepath.IsAbs(directory) {
		return m.Summary, errors.New("select an absolute Server directory")
	}
	stage, err := os.MkdirTemp(directory, ".curated-export-*")
	if err != nil {
		return m.Summary, err
	}
	defer os.RemoveAll(stage)
	blobs := filepath.Join(stage, "assets")
	if err = os.Mkdir(blobs, 0700); err != nil {
		return m.Summary, err
	}
	pack, err := backup.Create(ctx, backup.CreateOptions{Store: store, DestinationPath: filepath.Join(stage, snapshotFile), PrepareSnapshot: func(ctx context.Context, s *storage.SQLiteStore) error {
		if e := s.PreparePortableSnapshot(ctx); e != nil {
			return e
		}
		var e error
		m, e = inventory(ctx, s, cfg, blobs)
		return e
	}})
	if err != nil {
		return m.Summary, err
	}
	m.ID = uuid.NewString()
	m.Created = pack.CreatedAt.Format(time.RFC3339)
	m.DatabaseHash = pack.Files[0].SHA256
	m.Settings = map[string]any{"comicLibraryEnabled": cfg.ComicLibraryEnabled, "photoLibraryEnabled": cfg.PhotoLibraryEnabled, "curatedFrameExportFormat": cfg.CuratedFrameExportFormat, "curatedFrameExportMode": cfg.CuratedFrameExportMode, "comicReader": cfg.ComicReader, "photoViewer": cfg.PhotoViewer}
	data, err := json.Marshal(m)
	if err != nil {
		return m.Summary, err
	}
	if len(data) > manifestLimit {
		return m.Summary, errors.New("migration manifest exceeds supported size")
	}
	if err = os.WriteFile(filepath.Join(stage, catalogFile), data, 0600); err != nil {
		return m.Summary, err
	}
	if err = verifyBlobs(ctx, m, stage, false); err != nil {
		return m.Summary, err
	}
	target := filepath.Join(directory, "Curated-"+m.ID+".curated-library")
	if err = os.Rename(stage, target); err != nil {
		return m.Summary, err
	}
	m.Package = target
	return m.Summary, nil
}

// Inspect accepts a package directory, its manifest, or a disk with exactly one package at its root.
func Inspect(path string) (Manifest, error) {
	var m Manifest
	if !filepath.IsAbs(path) {
		return m, errors.New("select an absolute Server path")
	}
	if filepath.Base(path) == catalogFile {
		path = filepath.Dir(path)
	}
	if _, err := os.Stat(filepath.Join(path, catalogFile)); errors.Is(err, fs.ErrNotExist) {
		entries, e := os.ReadDir(path)
		if e != nil {
			return m, e
		}
		var candidates []string
		for _, v := range entries {
			if v.IsDir() && strings.HasSuffix(v.Name(), ".curated-library") {
				candidates = append(candidates, filepath.Join(path, v.Name()))
			}
		}
		if len(candidates) != 1 {
			return m, errors.New("select one Curated migration package directory")
		}
		path = candidates[0]
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return m, err
	}
	defer root.Close()
	f, err := root.Open(catalogFile)
	if err != nil {
		return m, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return m, err
	}
	if !info.Mode().IsRegular() || info.Size() > manifestLimit {
		return m, errors.New("invalid migration manifest")
	}
	if err = json.NewDecoder(io.LimitReader(f, manifestLimit)).Decode(&m); err != nil {
		return m, err
	}
	if _, err = uuid.Parse(m.ID); err != nil || m.Version != packageVersion || m.Roots == nil || !validHash(m.DatabaseHash) {
		return m, errors.New("unsupported migration manifest")
	}
	st, err := root.Lstat(snapshotFile)
	if err != nil {
		return m, err
	}
	if !st.Mode().IsRegular() {
		return m, errors.New("invalid catalog snapshot")
	}
	keys := map[string]bool{}
	for _, r := range m.Roots {
		if keys[r.Key] || r.Key == "" || r.Path == "" {
			return m, errors.New("invalid media root inventory")
		}
		keys[r.Key] = true
	}
	m.Package = path
	return m, nil
}

// cacheBlob is the path used by the imported Server's existing asset resolvers.
func cacheBlob(a Asset) string {
	folder := "portable-assets"
	if a.Ref.Table == "curated_frame_motions" {
		folder = "curated-frame-motions"
	}
	return filepath.Join("cache", folder, assetName(a))
}

// verifyBlobs reads back unique external assets before export publication and before the first switch.
func verifyBlobs(ctx context.Context, m Manifest, dir string, installed bool) error {
	seen := map[string]bool{}
	for i, a := range m.Assets {
		progress(ctx, "verify", i, len(m.Assets))
		if a.Root != "" || a.Missing {
			continue
		}
		if !validHash(a.Hash) {
			return errors.New("invalid asset digest")
		}
		rel := filepath.Join("assets", a.Hash)
		if installed {
			rel = cacheBlob(a)
		}
		if seen[rel] {
			continue
		}
		size, sum, e := inventoryFile(ctx, dir, rel, false, "")
		if e != nil {
			return e
		}
		if size != a.Size || sum != a.Hash {
			return fmt.Errorf("asset verification failed: %s", a.Ref.Path)
		}
		seen[rel] = true
	}
	return nil
}

// checkBlobSpace accounts for the extra cache files after the database restore preflight.
func checkBlobSpace(dir string, assets []Asset) error {
	free, err := diskutil.AvailableDiskBytes(dir)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range assets {
		if a.Missing || a.Root != "" {
			continue
		}
		p := cacheBlob(a)
		if seen[p] {
			continue
		}
		seen[p] = true
		if a.Size < 0 || uint64(a.Size) > free {
			return errors.New("insufficient space for migration assets")
		}
		free -= uint64(a.Size)
	}
	return nil
}
