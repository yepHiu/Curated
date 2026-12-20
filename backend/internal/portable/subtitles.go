package portable

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"curated-backend/internal/storage"
)

type Sidecar struct {
	Root     string `json:"root"`
	Relative string `json:"relative"`
	Size     int64  `json:"size"`
	Hash     string `json:"hash"`
	Missing  bool   `json:"missing,omitempty"`
}

// collectSubtitles inventories registered subtitle artifacts alongside their selected movie file.
func collectSubtitles(ctx context.Context, s *storage.SQLiteStore, m *Manifest) error {
	jobs, err := s.ListSubtitleRecords(ctx, "")
	if err != nil {
		return err
	}
	files := map[string]Asset{}
	roots := manifestIdentities(m.Roots)
	for _, a := range m.Assets {
		if a.Ref.Table == "movie_files" {
			files[a.Ref.ID] = a
		}
	}
	for _, job := range jobs {
		file := files[job.Job.FileID]
		for _, sub := range job.Job.Assets {
			name, e := localName(sub.Name)
			if e != nil || filepath.Base(name) != name {
				return errors.New("invalid subtitle filename")
			}
			rel := filepath.Join(filepath.Dir(filepath.FromSlash(file.Relative)), "sub", name)
			sc := Sidecar{Root: file.Root, Relative: filepath.ToSlash(rel), Size: sub.Size, Hash: sub.Hash}
			if file.Root != "" {
				size, hash, e := inventoryFile(ctx, roots[file.Root], rel, false, "")
				if e != nil && !errors.Is(e, fs.ErrNotExist) {
					return e
				}
				sc.Missing = e != nil || size != sc.Size || hash != sc.Hash || job.Revision != file.Revision
			} else {
				sc.Missing = true
			}
			if sc.Missing {
				m.Missing++
				if len(m.MissingExamples) < 50 {
					m.MissingExamples = append(m.MissingExamples, filepath.Join(roots[file.Root], rel))
				}
			}
			m.Subtitles = append(m.Subtitles, sc)
		}
	}
	return nil
}
func checkSubtitles(ctx context.Context, subs []Sidecar, b Bindings, r *Report) error {
	for _, s := range subs {
		if s.Missing {
			r.Missing++
			continue
		}
		root, ok := b[s.Root]
		if !ok {
			return errors.New("unknown subtitle root")
		}
		if root == "" {
			continue
		}
		rel, e := localName(s.Relative)
		if e != nil {
			return e
		}
		size, hash, e := inventoryFile(ctx, root, rel, false, "")
		if e != nil || size != s.Size || hash != s.Hash {
			r.problem(filepath.Join(root, rel))
		}
	}
	return ctx.Err()
}

// fileRevision uses the same size and modification time representation as the subtitle resolver.
func fileRevision(base, rel string) (string, error) {
	root, err := os.OpenRoot(base)
	if err != nil {
		return "", err
	}
	defer root.Close()
	st, err := root.Stat(rel)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano()), nil
}
func targetRevisions(m Manifest, b Bindings) ([]storage.PortableRevision, error) {
	var out []storage.PortableRevision
	if len(m.Subtitles) == 0 {
		return out, nil
	}
	for _, a := range m.Assets {
		if a.Revision == "" || b[a.Root] == "" || a.Missing || a.Ref.Table != "movie_files" {
			continue
		}
		rel, e := localName(a.Relative)
		if e != nil {
			return nil, e
		}
		rev, e := fileRevision(b[a.Root], rel)
		if e != nil {
			return nil, e
		}
		if rev != a.Revision {
			out = append(out, storage.PortableRevision{FileID: a.Ref.ID, From: a.Revision, To: rev})
		}
	}
	return out, nil
}
