package subtitles

import (
	"context"
	"strings"
	"time"

	"curated-backend/internal/storage"
)

type legacyRestartKey struct {
	movieID    string
	fileID     string
	audioTrack int
	sourcePath string
	revision   string
}

// The initial restart implementation created a replacement job with a restart-
// request ID. Link an unambiguous prior failure so it remains truthful history
// without requiring a second intervention. Never rewrite an active task's ID.
func (s *Service) reconcileLegacyRestarts(ctx context.Context) error {
	records, err := s.opt.Store.ListSubtitleRecords(ctx, "")
	if err != nil {
		return err
	}
	return s.reconcileLegacyRestartRecords(ctx, records)
}

func (s *Service) reconcileLegacyRestartRecords(ctx context.Context, records []storage.SubtitleRecord) error {
	hasRestart := false
	for i := range records {
		if strings.HasPrefix(records[i].RequestID, "restart-") {
			hasRestart = true
			break
		}
	}
	if !hasRestart {
		return nil
	}

	candidatesByKey := make(map[legacyRestartKey][]int)
	for i := range records {
		old := records[i]
		if old.Job.SupersededBy != "" || (old.Job.State != "failed" && old.Job.State != "blocked") {
			continue
		}
		key := legacyRestartKey{
			movieID:    old.Job.MovieID,
			fileID:     old.Job.FileID,
			audioTrack: old.AudioTrack,
			sourcePath: old.SourcePath,
			revision:   old.Revision,
		}
		candidatesByKey[key] = append(candidatesByKey[key], i)
	}

	for i := range records {
		next := records[i]
		if !strings.HasPrefix(next.RequestID, "restart-") {
			continue
		}
		created, err := time.Parse(time.RFC3339Nano, next.Job.CreatedAt)
		if err != nil {
			continue
		}
		key := legacyRestartKey{
			movieID:    next.Job.MovieID,
			fileID:     next.Job.FileID,
			audioTrack: next.AudioTrack,
			sourcePath: next.SourcePath,
			revision:   next.Revision,
		}
		var matches []int
		for _, idx := range candidatesByKey[key] {
			old := records[idx]
			if old.Job.ID == next.Job.ID || old.Job.SupersededBy != "" {
				continue
			}
			updated, err := time.Parse(time.RFC3339Nano, old.Job.UpdatedAt)
			if err == nil && updated.Before(created) {
				matches = append(matches, idx)
			}
		}
		// Older records have no explicit parent ID. Ambiguity must not silently
		// dismiss unrelated failures, including other audio tracks/generations.
		if len(matches) == 1 {
			idx := matches[0]
			old := records[idx]
			old.Job.SupersededBy = next.Job.ID
			if err := s.opt.Store.SaveSubtitleRecord(ctx, old); err != nil {
				return err
			}
			records[idx] = old
		}
	}
	return nil
}
