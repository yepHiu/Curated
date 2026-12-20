package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"curated-backend/internal/config"
	"curated-backend/internal/portable"
	"curated-backend/internal/processlock"
	"curated-backend/internal/storage"
)

// runPortable provides the same workflow to a headless host or a one-off maintenance container.
func runPortable(ctx context.Context, cfg config.Config, action, requestPath string, out io.Writer) error {
	base, err := filepath.Abs(cfg.DatabasePath)
	if err != nil {
		return err
	}
	lock, err := processlock.Acquire(base + ".runtime.lock")
	if err != nil {
		return err
	}
	defer lock.Release()
	state, err := portable.Status(base)
	if err != nil {
		return err
	}
	cfg.PortableBasePath = base
	portable.Configure(&cfg, state.Active)
	var q portable.Request
	if requestPath != "" {
		f, e := os.Open(requestPath)
		if e != nil {
			return e
		}
		defer f.Close()
		dec := json.NewDecoder(io.LimitReader(f, 1<<20))
		dec.DisallowUnknownFields()
		if e = dec.Decode(&q); e != nil {
			return e
		}
		if e = dec.Decode(&struct{}{}); !errors.Is(e, io.EOF) {
			return errors.New("expected one migration request object")
		}
	}
	if _, err = os.Stat(cfg.DatabasePath); err != nil {
		return err
	}
	store, err := storage.NewSQLiteStore(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()
	result, err := portable.Execute(ctx, cfg, store, action, q)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
