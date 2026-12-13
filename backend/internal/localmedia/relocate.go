package localmedia

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

func (s *Service) Relocate(ctx context.Context, id string, req contracts.LocalRelocateRequest) (contracts.LocalRelocatePreview, error) {
	var preview contracts.LocalRelocatePreview
	snapshot, err := s.store.PreviewLocalRoots(ctx, id, req.Roots)
	if err != nil {
		return preview, err
	}
	roots := map[string]*os.Root{}
	defer func() {
		for _, r := range roots {
			r.Close()
		}
	}()
	keys := make(map[string]string, len(snapshot.Files))
	seen := map[string]bool{}
	for _, file := range snapshot.Files {
		if err = ctx.Err(); err != nil {
			return preview, err
		}
		to := req.Roots[file.Root]
		root := roots[to]
		if root == nil {
			root, err = openRoot(to)
			if err != nil {
				return preview, storage.ErrLibraryConflict
			}
			roots[to] = root
		}
		if file.Key == "" || !filepath.IsLocal(file.Relative) || !contracts.IsSupportedVideoExtension(filepath.Ext(file.Relative)) {
			return preview, storage.ErrLibraryConflict
		}
		path := filepath.Join(to, file.Relative)
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			return preview, storage.ErrLibraryConflict
		}
		info, err := root.Lstat(file.Relative)
		if err != nil || !info.Mode().IsRegular() || !sameLength(file.Key, info.Size()) {
			return preview, storage.ErrLibraryConflict
		}
		key := fileIdentity(root, file.Relative, info)
		if key == "" || seen[key] {
			return preview, storage.ErrLibraryConflict
		}
		seen[key] = true
		keys[file.ID] = key
	}
	// JSON sorts map keys. Include both sets of identities and the exact root
	// mapping so neither a refreshed scan nor a changed request can reuse a preview.
	digest := sha256.New()
	if err = json.NewEncoder(digest).Encode([]any{id, req.Roots, snapshot, keys}); err != nil {
		return preview, err
	}
	preview.Total = len(keys)
	preview.Confirmation = fmt.Sprintf("%x", digest.Sum(nil))
	if req.Confirmation == "" {
		return preview, nil
	}
	if req.Confirmation != preview.Confirmation {
		return preview, storage.ErrLibraryConflict
	}
	s.policy.Lock()
	defer s.policy.Unlock()
	if err = s.store.RelocateLocalRoots(ctx, id, req.Roots, snapshot, keys); err != nil {
		return preview, err
	}
	s.policyChanged(id)
	return preview, nil
}
