package subtitles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"curated-backend/internal/executil"
	"curated-backend/internal/playback"
	"curated-backend/internal/storage"
)

type audioPreparation struct {
	stage    string
	uploaded string
	err      error
}

// The worker consumes these three events in order. Preparation can finish
// while the worker is polling the preceding task, even if polling fails.
func (s *Service) prepareAudio(ctx context.Context, r storage.SubtitleRecord, index int, offset int64, key string, workers *sync.WaitGroup) <-chan audioPreparation {
	events := make(chan audioPreparation, 3)
	workers.Add(1)
	go func() {
		defer workers.Done()
		defer close(events)
		events <- audioPreparation{stage: "extracting"}
		audio := filepath.Join(s.dir(checkpointID(r)), fmt.Sprintf("part-%04d.flac", index))
		start := time.Now()
		// The checkpoint has already created this directory.
		defer os.Remove(audio)
		extractCtx, stop := context.WithTimeout(ctx, 15*time.Minute)
		cmd := executil.CommandContext(extractCtx, playback.ResolveFFmpegCommand(s.opt.FFmpeg),
			"-nostdin", "-v", "error", "-y", "-ss", strconv.FormatFloat(float64(offset)/1000, 'f', 3, 64),
			"-i", r.SourcePath, "-t", "600", "-map", fmt.Sprintf("0:a:%d", r.AudioTrack), "-vn", "-ac", "1", "-ar", "16000", "-c:a", "flac", audio)
		err := cmd.Run()
		stop()
		if err != nil {
			events <- audioPreparation{err: fmt.Errorf("audio extraction failed (check audio track and FFmpeg)")}
			return
		}
		extracted := time.Now()
		events <- audioPreparation{stage: "uploading"}
		uploaded, err := s.opt.Provider.Upload(ctx, key, audio, r.Job.RecognitionModel)
		slog.Info("subtitle audio preparation", "taskId", r.Job.ID, "part", index+1,
			"extractMs", extracted.Sub(start).Milliseconds(), "uploadMs", time.Since(extracted).Milliseconds(), "uploaded", err == nil)
		events <- audioPreparation{uploaded: uploaded, err: err}
	}()
	return events
}

func (s *Service) recognizeParts(ctx context.Context, r *storage.SubtitleRecord, cp *checkpoint, key string) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	var prepared <-chan audioPreparation
	path := s.cpPath(checkpointID(*r))
	for i := range cp.Parts {
		p := &cp.Parts[i]
		if p.Recognized {
			continue
		}
		if err := s.validateSource(ctx, *r); err != nil {
			return err
		}
		if p.TaskID == "" {
			if p.Submitted {
				return fmt.Errorf("recognition submission result unknown; start a new generation to submit again")
			}
			if prepared == nil {
				prepared = s.prepareAudio(ctx, *r, i, p.Offset, key, &workers)
			}
			var uploaded string
			for event := range prepared {
				if event.err != nil {
					return event.err
				}
				if event.stage != "" {
					if err := s.update(ctx, r, event.stage, i, len(cp.Parts)); err != nil {
						return err
					}
				} else {
					uploaded = event.uploaded
				}
			}
			prepared = nil
			if err := s.validateSource(ctx, *r); err != nil {
				return err
			}
			p.Submitted = true
			if err := writeJSON(path, cp); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			id, err := s.opt.Provider.Submit(ctx, key, uploaded, r.Job.RecognitionModel)
			if err != nil {
				return err
			}
			p.TaskID = id
			if err := writeJSON(path, cp); err != nil {
				return err
			}
		}
		if err := s.update(ctx, r, "recognizing", i, len(cp.Parts)); err != nil {
			return err
		}
		if i+1 < len(cp.Parts) {
			next := cp.Parts[i+1]
			if !next.Recognized && next.TaskID == "" && !next.Submitted {
				prepared = s.prepareAudio(ctx, *r, i+1, next.Offset, key, &workers)
			}
		}
		start := time.Now()
		cues, err := s.waitRecognition(ctx, key, p.TaskID)
		slog.Info("subtitle recognition wait", "taskId", r.Job.ID, "part", i+1, "waitMs", time.Since(start).Milliseconds(), "completed", err == nil)
		if err != nil {
			var failed *RecognitionTaskFailed
			if errors.As(err, &failed) {
				p.TaskID, p.Submitted = "", false
				if saveErr := writeJSON(path, cp); saveErr != nil {
					return saveErr
				}
			}
			return err
		}
		for j := range cues {
			cues[j].Begin += p.Offset
			cues[j].End += p.Offset
			cues[j].ID = i*100000 + j + 1
		}
		p.Cues, p.Recognized = cues, true
		if err := writeJSON(path, cp); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) waitRecognition(ctx context.Context, key, id string) ([]Cue, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	for {
		cues, done, err := s.opt.Provider.Result(ctx, key, id)
		if err != nil || done {
			return cues, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}
