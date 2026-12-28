package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/playback"
)

type fileMetaProbeKey struct {
	path    string
	size    int64
	mtimeNS int64
}

func (a *App) probeMovieFileMediaMetadata(ctx context.Context, cleanPath string) (durationSec float64, resolution string) {
	info, err := a.probeMediaInfoWithPersistentCache(ctx, cleanPath)
	if err == nil {
		durationSec = info.DurationSec
		resolution = playback.FormatVideoResolution(info.Width, info.Height)
	}
	if durationSec <= 0 {
		if dur, durErr := playback.ProbeMediaDuration(ctx, cleanPath, a.cfg.Player.FFmpegCommand); durErr == nil && dur > 0 {
			durationSec = dur
		}
	}
	return durationSec, resolution
}

// EnrichMovieFilesMetadata backfills missing fileSize, durationSec, and resolution on present movie files
// using stat + cached/bounded ffprobe probing, persisting any newly discovered attributes.
func (a *App) EnrichMovieFilesMetadata(ctx context.Context, files []contracts.MovieFileDTO) {
	if a == nil || a.store == nil || len(files) == 0 {
		return
	}
	needsAny := false
	for i := range files {
		if files[i].Status != "vanished" && strings.TrimSpace(files[i].Location) != "" &&
			(files[i].FileSize <= 0 || files[i].DurationSec <= 0 || strings.TrimSpace(files[i].Resolution) == "") {
			needsAny = true
			break
		}
	}
	if !needsAny {
		return
	}

	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	for i := range files {
		if files[i].Status == "vanished" || strings.TrimSpace(files[i].Location) == "" {
			continue
		}
		needsSize := files[i].FileSize <= 0
		needsProbe := files[i].DurationSec <= 0 || strings.TrimSpace(files[i].Resolution) == ""
		if !needsSize && !needsProbe {
			continue
		}

		cleanPath := filepath.Clean(files[i].Location)
		info, err := os.Stat(cleanPath)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		size, mtimeNS := info.Size(), info.ModTime().UnixNano()
		dur, res := files[i].DurationSec, strings.TrimSpace(files[i].Resolution)

		if needsProbe {
			key := fileMetaProbeKey{path: cleanPath, size: size, mtimeNS: mtimeNS}
			if _, failed := a.fileMetaProbeFailed.Load(key); !failed {
				probedDur, probedRes := a.probeMovieFileMediaMetadata(probeCtx, cleanPath)
				if probedDur > 0 {
					dur = probedDur
				}
				if probedRes != "" {
					res = probedRes
				}
				if probedDur <= 0 && probedRes == "" && probeCtx.Err() == nil {
					a.fileMetaProbeFailed.Store(key, struct{}{})
				}
			}
		}

		improved := (size > 0 && files[i].FileSize <= 0) ||
			(dur > 0 && files[i].DurationSec <= 0) ||
			(res != "" && strings.TrimSpace(files[i].Resolution) == "")
		if improved {
			_ = a.store.UpdateMovieFileMediaMetadata(ctx, files[i].ID, size, mtimeNS, dur, res)
			if size > 0 {
				files[i].FileSize = size
			}
			if dur > 0 {
				files[i].DurationSec = dur
			}
			if res != "" {
				files[i].Resolution = res
			}
		}
	}
}

func (a *App) ensureMovieFilesMediaMetadata(ctx context.Context, movieID string) {
	if a == nil || a.store == nil || strings.TrimSpace(movieID) == "" {
		return
	}
	files, err := a.store.ListMovieFiles(ctx, movieID, "")
	if err != nil || len(files) == 0 {
		return
	}
	a.EnrichMovieFilesMetadata(ctx, files)
}
