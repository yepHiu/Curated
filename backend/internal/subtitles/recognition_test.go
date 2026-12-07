package subtitles

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"curated-backend/internal/executil"
)

type lookaheadProvider struct {
	fakeProvider
	uploading     chan struct{}
	blockUpload   bool
	uploadStopped chan struct{}
}

func (p *lookaheadProvider) Upload(ctx context.Context, _, _ string, _ ...string) (string, error) {
	close(p.uploading)
	defer close(p.uploadStopped)
	if p.blockUpload {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "oss://second", nil
}

func (p *lookaheadProvider) Result(ctx context.Context, _, id string) ([]Cue, bool, error) {
	if id == "first" {
		select {
		case <-p.uploading:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		if p.blockUpload {
			return nil, false, errors.New("poll interrupted")
		}
	}
	return []Cue{{Begin: 100, End: 300, Text: id}}, true, nil
}

func TestRecognitionPreparesNextPartWhilePollingAndJoinsOnFailure(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg not installed")
	}
	for _, tc := range []struct {
		name      string
		interrupt bool
	}{{"complete", false}, {"interrupted", true}} {
		t.Run(tc.name, func(t *testing.T) {
			opt, r := fixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			if err := executil.CommandContext(ctx, ffmpeg, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=duration=2", r.SourcePath).Run(); err != nil {
				t.Fatal(err)
			}
			r.Revision, err = revision(r.SourcePath)
			if err != nil {
				t.Fatal(err)
			}
			p := &lookaheadProvider{uploading: make(chan struct{}), uploadStopped: make(chan struct{}), blockUpload: tc.interrupt}
			opt.Provider, opt.FFmpeg = p, ffmpeg
			s := Service{opt: opt}
			cp := checkpoint{Version: 1, Duration: 2, Parts: []part{{Submitted: true, TaskID: "first"}, {Offset: 1000}}}
			path := s.cpPath(r.Job.ID)
			if err := writeJSON(path, cp); err != nil {
				t.Fatal(err)
			}
			err := s.recognizeParts(ctx, &r, &cp, "key")
			select {
			case <-p.uploadStopped:
			default:
				t.Fatal("preparation outlived worker")
			}
			if tc.interrupt {
				raw, readErr := os.ReadFile(path)
				var saved checkpoint
				if err == nil || readErr != nil || json.Unmarshal(raw, &saved) != nil || saved.Parts[0].TaskID != "first" || saved.Parts[1].Submitted || p.calls != 0 {
					t.Fatalf("unrecoverable state or speculative submission: %+v, %v", saved, err)
				}
				return
			}
			if err != nil || p.calls != 1 || cp.Parts[0].Cues[0].ID != 1 || cp.Parts[1].Cues[0].Begin != 1100 || cp.Parts[1].Cues[0].ID != 100001 {
				t.Fatalf("unexpected submission count or timeline: %+v, %v", cp, err)
			}
		})
	}
}
