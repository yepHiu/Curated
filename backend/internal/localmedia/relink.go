package localmedia

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// Unix and Windows keys both end in :size:mtime. A matching length is
// necessary for a move, never sufficient to relink without confirmation.
func sameLength(key string, size int64) bool {
	if key == "" { // Entries predating file identity.
		return true
	}
	fields := strings.Split(key, ":")
	return len(fields) >= 3 && fields[len(fields)-2] == strconv.FormatInt(size, 10)
}

func (s *Service) Relink(ctx context.Context, library, movie string, req contracts.LocalRelinkRequest) (contracts.LocalRelinkPreview, error) {
	var preview contracts.LocalRelinkPreview
	if !filepath.IsAbs(req.Path) || filepath.Clean(req.Path) != req.Path || !contracts.IsSupportedVideoExtension(filepath.Ext(req.Path)) {
		return preview, storage.ErrLibraryInvalid
	}
	s.policy.Lock()
	defer s.policy.Unlock()
	from, oldRel, err := s.store.LocalMediaPath(ctx, library, movie)
	if err != nil {
		return preview, err
	}
	libs, err := s.store.LocalLibraries(ctx)
	if err != nil {
		return preview, err
	}
	var dir, rel string
	for _, lib := range libs {
		if lib.ID != library {
			continue
		}
		for _, path := range lib.Roots {
			if r, e := filepath.Rel(path, req.Path); e == nil && filepath.IsLocal(r) {
				dir, rel = path, r
				break
			}
		}
	}
	if dir == "" {
		return preview, storage.ErrLibraryInvalid
	}
	pair, err := s.store.LocalRelinkPair(ctx, library, movie, dir, rel)
	if err != nil {
		return preview, err
	}
	if pair.SourceRoot != from || pair.SourceRel != oldRel {
		return preview, storage.ErrLibraryConflict
	}
	preview.From = filepath.Join(from, oldRel)
	preview.To = filepath.Join(dir, rel)
	// Reject a live source, a link, or an indeterminate permission failure.
	if _, err := os.Lstat(preview.From); !errors.Is(err, fs.ErrNotExist) {
		return preview, storage.ErrLibraryConflict
	}
	root, err := openRoot(dir)
	if err != nil {
		return preview, storage.ErrLibraryConflict
	}
	defer root.Close()
	resolved, err := filepath.EvalSymlinks(preview.To)
	if err != nil || resolved != preview.To {
		return preview, storage.ErrLibraryConflict
	}
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || !sameLength(pair.SourceKey, info.Size()) || fileIdentity(root, rel, info) != pair.TargetKey {
		return preview, storage.ErrLibraryConflict
	}
	data, err := json.Marshal([]any{library, movie, pair})
	if err != nil {
		return preview, err
	}
	preview.Confirmation = fmt.Sprintf("%x", sha256.Sum256(data))
	if req.Confirmation == "" {
		return preview, nil
	}
	if req.Confirmation != preview.Confirmation {
		return preview, storage.ErrLibraryConflict
	}
	if err = s.store.RelinkLocalMovie(ctx, library, movie, pair); err != nil {
		return preview, err
	}
	s.policyChanged(library)
	return preview, nil
}
