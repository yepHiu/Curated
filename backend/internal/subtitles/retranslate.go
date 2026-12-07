package subtitles

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"curated-backend/internal/storage"
)

func (s *Service) retranslationCheckpoint(ctx context.Context, r storage.SubtitleRecord) (checkpoint, error) {
	source, err := s.opt.Store.SubtitleRecord(ctx, r.Job.RetranslateFromJobID)
	if err != nil || source.Job.State != "completed" || source.Job.MovieID != r.Job.MovieID ||
		source.Job.FileID != r.Job.FileID || source.Revision != r.Revision || source.AudioTrack != r.AudioTrack {
		return checkpoint{}, fmt.Errorf("no matching completed subtitles for this file revision and audio track")
	}
	oldModel, err := recognitionModel([]string{source.Job.RecognitionModel})
	currentModel, currentErr := recognitionModel([]string{r.Job.RecognitionModel})
	if err != nil || currentErr != nil || oldModel != currentModel {
		return checkpoint{}, fmt.Errorf("subtitle recognition model differs from the source task")
	}
	for _, asset := range source.Job.Assets {
		if asset.FileID == r.Job.FileID && asset.Language == "ja" && asset.Format == "srt" {
			_, raw, err := readSubtitleAsset(r.SourcePath, asset)
			if err != nil {
				return checkpoint{}, err
			}
			return checkpointFromSRT(raw)
		}
	}
	return checkpoint{}, fmt.Errorf("source task has no Japanese SRT")
}

// Only called for an authenticated, hash-verified SRT written by publish.
func checkpointFromSRT(raw []byte) (checkpoint, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	var cues []Cue
	var endMs int64
	for _, block := range strings.Split(strings.TrimSpace(text), "\n\n") {
		number, body, _ := strings.Cut(block, "\n")
		timeline, dialogue, _ := strings.Cut(body, "\n")
		from, to, _ := strings.Cut(timeline, " --> ")
		begin, okBegin := parseSubtitleTime(from)
		end, okEnd := parseSubtitleTime(to)
		id := len(cues) + 1
		if number != strconv.Itoa(id) || !okBegin || !okEnd || end <= begin || strings.TrimSpace(dialogue) == "" {
			return checkpoint{}, fmt.Errorf("invalid generated SRT at cue %d", id)
		}
		cues = append(cues, Cue{ID: id, Begin: begin, End: end, Text: dialogue})
		endMs = max(endMs, end)
	}
	return checkpoint{Version: 1, Duration: float64(endMs) / 1000, Parts: []part{{Recognized: true, Cues: cues}}}, nil
}

func parseSubtitleTime(value string) (int64, bool) {
	var h, m, s, ms int64
	if _, err := fmt.Sscanf(value, "%d:%d:%d,%d", &h, &m, &s, &ms); err != nil {
		return 0, false
	}
	total := ((h*60+m)*60+s)*1000 + ms
	return total, total >= 0 && timestamp(total) == value
}
