package localmedia

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
)

type Player interface {
	Enabled() bool
	Launch(context.Context, string, float64, string) error
}

// Only the configured launcher receives the verified path. Neither executable,
// arguments nor a file path come from the playback request.
func (s *Service) Play(ctx context.Context, library, movie string, player Player) error {
	s.policy.RLock()
	defer s.policy.RUnlock()
	item, err := s.store.LocalMovie(ctx, library, movie)
	if err != nil {
		return err
	}
	f, err := s.Open(ctx, library, movie)
	if err != nil {
		return sql.ErrNoRows
	}
	defer f.Close()
	root, rel, err := s.store.LocalMediaPath(ctx, library, movie)
	if err != nil {
		return err
	}
	path := filepath.Join(root, rel)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return sql.ErrNoRows
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return sql.ErrNoRows
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(opened, info) {
		return sql.ErrNoRows
	}
	start := item.Position
	if start >= item.Duration {
		start = 0
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return player.Launch(context.Background(), path, start, item.Title)
}
