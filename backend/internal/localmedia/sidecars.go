package localmedia

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"curated-backend/internal/contracts"
)

const (
	maxPoster   = 10 << 20
	maxSubtitle = 2 << 20
)

func matchSidecar(root *os.Root, video string, limit int64, extensions ...string) string {
	stem := strings.TrimSuffix(video, filepath.Ext(video))
	for _, ext := range extensions {
		if info, err := root.Lstat(stem + ext); err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= limit {
			return ext
		}
	}
	return ""
}

func readSibling(root *os.Root, path string, limit int64) ([]byte, error) {
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fs.ErrNotExist
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil, fs.ErrNotExist
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, fs.ErrNotExist
	}
	return data, nil
}

// A subtitle has the exact video stem, optionally followed by one language
// tag. The scan stores only a presence marker. Rebuild the bounded list from
// siblings on demand so no filename ever comes from a client.
var languageSuffix = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,2}$`)

const maxTracks = 8

func isSubtitle(path string) bool { ext := filepath.Ext(path); return ext == ".srt" || ext == ".vtt" }

type subtitleFile struct{ path, language string }
type subtitleIndex map[string][]subtitleFile

func (index subtitleIndex) add(path string, d fs.DirEntry) {
	if !isSubtitle(path) || !d.Type().IsRegular() {
		return
	}
	info, err := d.Info()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxSubtitle {
		return
	}
	stem := strings.TrimSuffix(path, filepath.Ext(path))
	index[stem] = append(index[stem], subtitleFile{path, ""})
	tag := filepath.Ext(stem)
	if lang := strings.TrimPrefix(tag, "."); languageSuffix.MatchString(lang) {
		base := strings.TrimSuffix(stem, tag)
		index[base] = append(index[base], subtitleFile{path, lang})
	}
}
func (index subtitleIndex) forVideo(rel string) []subtitleFile {
	tracks := index[strings.TrimSuffix(rel, filepath.Ext(rel))]
	slices.SortFunc(tracks, func(a, b subtitleFile) int {
		if a.language != b.language {
			return strings.Compare(a.language, b.language)
		}
		return strings.Compare(filepath.Ext(b.path), filepath.Ext(a.path))
	})
	return tracks[:min(len(tracks), maxTracks)]
}

// Callers hold the policy read lock until the bounded read completes.
func (s *Service) sidecarRoot(ctx context.Context, library, movie string, subtitle bool) (*os.Root, string, string, error) {
	path, rel, key, poster, sub, err := s.store.LocalSidecars(ctx, library, movie)
	ext := poster
	if subtitle {
		ext = sub
	}
	if err != nil || !filepath.IsLocal(rel) || ext == "" {
		return nil, "", "", fs.ErrNotExist
	}
	root, err := openRoot(path)
	if err != nil {
		return nil, "", "", err
	}
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || (key != "" && fileIdentity(root, rel, info) != key) {
		root.Close()
		return nil, "", "", fs.ErrNotExist
	}
	return root, rel, ext, nil
}
func (s *Service) Subtitles(ctx context.Context, library, movie string) ([]contracts.LocalSubtitle, error) {
	s.policy.RLock()
	defer s.policy.RUnlock()
	root, rel, _, err := s.sidecarRoot(ctx, library, movie, true)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir := filepath.Dir(rel)
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(dir))
	if err != nil {
		return nil, err
	}
	index := subtitleIndex{}
	prefix := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)) + "."
	for _, d := range entries {
		if strings.HasPrefix(d.Name(), prefix) {
			index.add(filepath.Join(dir, d.Name()), d)
		}
	}
	var result []contracts.LocalSubtitle
	remaining := 8 << 20
	for _, track := range index.forVideo(rel) {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		data, err := readSibling(root, track.path, int64(min(maxSubtitle, remaining)))
		if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || !bytes.Contains(data, []byte("-->")) {
			continue
		}
		ext := filepath.Ext(track.path)
		if ext == ".vtt" && !bytes.HasPrefix(bytes.TrimPrefix(data, []byte("\uFEFF")), []byte("WEBVTT")) {
			continue
		}
		remaining -= len(data)
		result = append(result, contracts.LocalSubtitle{Format: ext[1:], Language: track.language, Text: string(data)})
	}
	if len(result) == 0 {
		return nil, fs.ErrNotExist
	}
	return result, nil
}
func (s *Service) Sidecar(ctx context.Context, library, movie string, subtitle bool) ([]byte, string, error) {
	if subtitle {
		tracks, err := s.Subtitles(ctx, library, movie)
		if err != nil {
			return nil, "", err
		}
		return []byte(tracks[0].Text), tracks[0].Format, nil
	}
	s.policy.RLock()
	defer s.policy.RUnlock()
	root, rel, ext, err := s.sidecarRoot(ctx, library, movie, false)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	data, err := readSibling(root, strings.TrimSuffix(rel, filepath.Ext(rel))+ext, maxPoster)
	if err != nil {
		return nil, "", err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || config.Width*config.Height > 32_000_000 {
		return nil, "", fs.ErrNotExist
	}
	return data, "image/" + format, nil
}
