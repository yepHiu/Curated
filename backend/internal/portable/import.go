package portable

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/google/uuid"

	"curated-backend/internal/backup"
	"curated-backend/internal/pathmigration"
	"curated-backend/internal/storage"
)

// Bindings contains a user-approved absolute path or an explicit empty value for each media root.
type Bindings map[string]string
type Report struct {
	Available int      `json:"available"`
	Deferred  int      `json:"deferred"`
	Missing   int      `json:"missing"`
	Problems  []string `json:"problems"`
	Conflicts int      `json:"conflicts"`
}

// problem bounds the example list without losing the total conflict count.
func (r *Report) problem(s string) {
	r.Conflicts++
	if len(r.Problems) < 50 {
		r.Problems = append(r.Problems, s)
	}
}

// localName converts a portable relative path, rejecting traversal and foreign path separators.
func localName(v string) (string, error) {
	if v == "." || strings.ContainsAny(v, "\\:") {
		return "", fmt.Errorf("invalid portable path %q", v)
	}
	return filepath.Localize(v)
}

// validateBindings normalizes the user-selected mount points before any filesystem reads.
func validateBindings(m Manifest, b Bindings) (Bindings, error) {
	if len(b) != len(m.Roots) {
		return nil, errors.New("choose or defer each media directory")
	}
	out := Bindings{}
	used := map[string]string{}
	for _, r := range m.Roots {
		p, ok := b[r.Key]
		if !ok {
			return nil, errors.New("missing root selection")
		}
		if p == "" {
			out[r.Key] = ""
			continue
		}
		if !filepath.IsAbs(p) {
			return nil, errors.New("an absolute Server directory is required")
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(real)
		if err != nil || !st.IsDir() {
			return nil, fmt.Errorf("unavailable directory %s", p)
		}
		if err = addBinding(used, r.Path, real); err != nil {
			return nil, err
		}
		out[r.Key] = real
	}
	return out, nil
}

// addBinding checks the layout without probing the disk, including previously connected offline volumes.
func addBinding(used map[string]string, source, target string) error {
	key := target
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	if old, ok := used[key]; ok && old != source {
		return fmt.Errorf("duplicate destination %s", target)
	}
	for dest, src := range used {
		rel, in := pathmigration.Relative(dest, key)
		srcRel, srcIn := pathmigration.Relative(src, source)
		if !in {
			rel, in = pathmigration.Relative(key, dest)
			srcRel, srcIn = pathmigration.Relative(source, src)
		}
		if in && (!srcIn || rel != srcRel) {
			return fmt.Errorf("overlapping destination directories: %s, %s", dest, target)
		}
	}
	used[key] = source
	return nil
}

// Check verifies every selected root against the snapshot's recorded samples; it never changes the target.
func Check(ctx context.Context, m Manifest, bindings Bindings) (Report, error) {
	r := Report{Problems: []string{}}
	bound, err := validateBindings(m, bindings)
	if err != nil {
		return r, err
	}
	seen := map[string]string{}
	for i, a := range m.Assets {
		progress(ctx, "check", i, len(m.Assets))
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if a.Ref.Table == "movies" {
			continue
		}
		if a.Missing {
			r.Missing++
			continue
		}
		if a.Root == "" {
			continue
		}
		target, ok := bound[a.Root]
		if !ok {
			return r, errors.New("unknown media root in manifest")
		}
		rel, err := localName(a.Relative)
		if err != nil {
			return r, err
		}
		if target == "" {
			if media(a.Ref.Table) {
				r.Deferred++
			}
			continue
		}
		if media(a.Ref.Table) {
			dest := filepath.Join(target, rel)
			key := a.Ref.Table + "/" + strings.ToLower(dest)
			if prev, ok := seen[key]; ok {
				p, e := os.Stat(prev)
				q, f := os.Stat(dest)
				if prev == dest || (e == nil && f == nil && os.SameFile(p, q)) {
					r.problem(dest)
					continue
				}
			}
			seen[key] = dest
		}
		size, hash, err := inventoryFile(ctx, target, rel, true, "")
		if err != nil || size != a.Size || hash != a.Hash {
			r.problem(filepath.Join(target, rel))
			continue
		}
		if media(a.Ref.Table) {
			r.Available++
		}
	}
	err = checkSubtitles(ctx, m.Subtitles, bound, &r)
	return r, err
}

// targetPaths validates the restored database inventory and only emits paths beneath authorized destinations.
func targetPaths(refs []storage.PortablePath, m Manifest, b Bindings, dir string) ([]string, error) {
	identities := manifestIdentities(m.Roots)
	if len(identities) != len(m.Roots) || !reflect.DeepEqual(collectRootIdentities(refs), identities) {
		return nil, errors.New("root inventory differs from database")
	}
	targets := make([]string, len(refs))
	i := 0
	for j, r := range refs {
		if isRoot(r.Table) {
			targets[j] = boundPath(dir, r.Table+"/"+r.ID, b)
			continue
		}
		if i >= len(m.Assets) || r != m.Assets[i].Ref {
			return nil, errors.New("file inventory differs from database")
		}
		a := m.Assets[i]
		i++
		switch {
		case a.Root != "":
			relative, inside := pathmigration.Relative(identities[a.Root], r.Path)
			if !inside || !sameDomain(r.Table, a.Root) || a.Relative != relative {
				return nil, errors.New("relative path differs from source database")
			}
			if _, ok := b[a.Root]; !ok {
				return nil, errors.New("unknown root")
			}
			rel, err := localName(a.Relative)
			if err != nil {
				return nil, err
			}
			targets[j] = filepath.Join(boundPath(dir, a.Root, b), rel)
		case a.Ref.Table == "curated_frame_motions":
			if !validHash(a.Hash) && !a.Missing {
				return nil, errors.New("invalid motion digest")
			}
			targets[j] = assetName(a)
		case a.Missing:
			targets[j] = filepath.Join(dir, "unavailable", assetName(a))
		case a.Ref.Table == "actors" || a.Ref.Table == "media_assets":
			if !validHash(a.Hash) {
				return nil, errors.New("invalid asset digest")
			}
			targets[j] = filepath.Join(dir, "cache", "portable-assets", assetName(a))
		default:
			return nil, fmt.Errorf("media %s has no root", r.Path)
		}
	}
	if i != len(m.Assets) {
		return nil, errors.New("extra entries in file inventory")
	}
	return targets, nil
}

// boundPath isolates deferred roots behind a path that is never created or watched as an online mount.
func boundPath(dir, key string, b Bindings) string {
	if b[key] != "" {
		return b[key]
	}
	hash := sha256.Sum256([]byte(key))
	return filepath.Join(dir, "unconnected", hex.EncodeToString(hash[:]))
}
func collectRootIdentities(refs []storage.PortablePath) map[string]string {
	return manifestIdentities(collectRoots(refs))
}
func manifestIdentities(roots []Root) map[string]string {
	m := map[string]string{}
	for _, r := range roots {
		m[r.Key] = r.Path
	}
	return m
}
func validHash(v string) bool {
	bytes, err := hex.DecodeString(v)
	return err == nil && len(bytes) == sha256.Size && v == strings.ToLower(v)
}

// assetName derives a filesystem-safe name independently of the source's directory syntax.
func assetName(a Asset) string {
	sum := a.Hash
	if !validHash(sum) {
		key := sha256.Sum256([]byte(a.Ref.Path))
		sum = hex.EncodeToString(key[:])
	}
	ext := strings.ToLower(filepath.Ext(a.Ref.Path))
	if len(ext) > 10 || strings.Trim(ext, ".abcdefghijklmnopqrstuvwxyz0123456789") != "" {
		ext = ""
	}
	return sum + ext
}

// copyAsset restores a verified blob inside a new private cache. OpenRoot confines reads to the package.
func copyAsset(root *os.Root, a Asset, dir string, done map[string]bool) error {
	if a.Root != "" || a.Missing {
		return nil
	}
	if !validHash(a.Hash) || a.Size < 0 {
		return errors.New("invalid blob")
	}
	target := filepath.Join(dir, cacheBlob(a))
	if done[target] {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	src, err := root.Open(filepath.Join("assets", a.Hash))
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != a.Size {
		return errors.New("asset size mismatch")
	}
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(dst, h), src)
	closeErr := dst.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if hex.EncodeToString(h.Sum(nil)) != a.Hash {
		return errors.New("asset checksum mismatch")
	}
	done[target] = true
	return nil
}

// Prepare restores into a unique private directory; only a complete verified candidate receives a receipt.
func Prepare(ctx context.Context, base string, m Manifest, b Bindings) (string, error) {
	bound, err := validateBindings(m, b)
	if err != nil {
		return "", err
	}
	r, err := Check(ctx, m, bound)
	if err != nil {
		return "", err
	}
	if r.Conflicts > 0 {
		return "", fmt.Errorf("%d media paths failed verification", r.Conflicts)
	}
	state, err := Status(base)
	if err != nil {
		return "", err
	}
	if state.Pending != "" {
		return "", errors.New("a library switch is already scheduled")
	}
	if state.Prepared != "" && state.Failure == "" {
		receipt, e := ReadReceipt(base, state.Prepared)
		if e == nil && receipt.Snapshot == m.ID && reflect.DeepEqual(receipt.Bindings, bound) {
			cached := candidateDir(base, state.Prepared)
			if st, e := os.Stat(filepath.Join(cached, "curated.db")); e == nil && st.Mode().IsRegular() && verifyBlobs(ctx, m, cached, true) == nil {
				return state.Prepared, nil
			}
		}
	}
	id := uuid.NewString()
	dir := filepath.Join(base+".libraries", id)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	pkg, err := os.OpenRoot(m.Package)
	if err != nil {
		return "", err
	}
	defer pkg.Close()
	snapshot := filepath.Join(m.Package, snapshotFile)
	if st, e := os.Lstat(snapshot); e != nil || !st.Mode().IsRegular() {
		return "", errors.New("library snapshot must be a regular file")
	}
	db := filepath.Join(dir, "curated.db")
	progress(ctx, "restore", 0, 0)
	restored, err := backup.Restore(ctx, backup.RestoreOptions{PreflightOptions: backup.PreflightOptions{BackupPath: snapshot, TargetDatabase: db}, Confirm: true})
	if err != nil {
		return "", err
	}
	var digest string
	for _, f := range restored.Manifest.Files {
		if f.Kind == "database" {
			digest = f.SHA256
		}
	}
	if !validHash(digest) || m.DatabaseHash != digest {
		return "", errors.New("snapshot differs from migration manifest")
	}
	s, err := storage.NewSQLiteStore(db)
	if err != nil {
		return "", err
	}
	defer s.Close()
	if err = s.Migrate(ctx); err != nil {
		return "", err
	}
	refs, err := s.PortablePaths(ctx)
	if err != nil {
		return "", err
	}
	targets, err := targetPaths(refs, m, bound, dir)
	if err != nil {
		return "", err
	}
	if err = checkBlobSpace(dir, m.Assets); err != nil {
		return "", err
	}
	done := map[string]bool{}
	for i, a := range m.Assets {
		progress(ctx, "restore", i, len(m.Assets))
		if err = ctx.Err(); err != nil {
			return "", err
		}
		if err = copyAsset(pkg, a, dir, done); err != nil {
			return "", err
		}
	}
	revisions, err := targetRevisions(m, bound)
	if err != nil {
		return "", err
	}
	if err = s.BindPortablePaths(ctx, refs, targets, revisions...); err != nil {
		return "", err
	}
	if _, err = s.CheckIntegrity(ctx); err != nil {
		return "", err
	}
	settings := map[string]any{"defaultImportLibraryPathId": "", "defaultComicImportLibraryPathId": "", "defaultPhotoImportLibraryPathId": ""}
	for _, key := range preferenceKeys {
		if v, exists := m.Settings[key]; exists {
			settings[key] = v
		}
	}
	for _, key := range []string{"autoLibraryWatch", "autoPhotoLibraryWatch", "autoComicLibraryWatch", "autoActorProfileScrape", "organizeLibrary"} {
		settings[key] = false
	}
	if err = writeJSON(filepath.Join(dir, "library-config.cfg"), settings); err != nil {
		return "", err
	}
	if err = writeJSON(filepath.Join(dir, catalogFile), m); err != nil {
		return "", err
	}
	if err = writeJSON(filepath.Join(dir, "receipt.json"), Receipt{Snapshot: m.ID, Created: m.Created, Report: r, Bindings: bound, Roots: m.Roots}); err != nil {
		return "", err
	}
	state.Prepared = id
	state.Failure = ""
	if err = writeJSON(base+".migration.json", state); err != nil {
		return "", err
	}
	ok = true
	return id, nil
}

// writeJSON atomically replaces a small private maintenance record.
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".record-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err = json.NewEncoder(tmp).Encode(v); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// readJSON distinguishes a missing local record from a corrupted record.
func readJSON(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, manifestLimit)).Decode(v)
}
