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
	"strings"
	"unicode/utf8"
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

// The request never supplies a filename or extension. Recheck the live grant
// on every access and fence the bounded read against policy changes.
func (s *Service) Sidecar(ctx context.Context, library, movie string, subtitle bool) ([]byte, string, error) {
	s.policy.RLock()
	defer s.policy.RUnlock()
	path, rel, key, poster, sub, err := s.store.LocalSidecars(ctx, library, movie)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, "", fs.ErrNotExist
	}
	ext, limit := poster, int64(maxPoster)
	if subtitle {
		ext, limit = sub, maxSubtitle
	}
	if ext == "" {
		return nil, "", fs.ErrNotExist
	}
	root, err := openRoot(path)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() || (key != "" && fileIdentity(root, rel, info) != key) {
		return nil, "", fs.ErrNotExist
	}
	data, err := readSibling(root, strings.TrimSuffix(rel, filepath.Ext(rel))+ext, limit)
	if err != nil {
		return nil, "", err
	}
	if subtitle {
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || !bytes.Contains(data, []byte("-->")) {
			return nil, "", fs.ErrNotExist
		}
		if ext == ".vtt" && !bytes.HasPrefix(bytes.TrimPrefix(data, []byte("\uFEFF")), []byte("WEBVTT")) {
			return nil, "", fs.ErrNotExist
		}
		return data, ext[1:], nil
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || config.Width*config.Height > 32_000_000 {
		return nil, "", fs.ErrNotExist
	}
	return data, "image/" + format, nil
}
