package subtitles

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
)

func TestRetranslateExistingSRTWithoutRecognition(t *testing.T) {
	ctx := context.Background()
	opt, old := fixture(t)
	old.AudioTrack = 2 // Legacy record: the public job did not contain an audio track or ASR model.
	cues := []Cue{{ID: 1, Begin: 1500, End: 2700, Text: "原文\n次行", Translation: "旧"},
		{ID: 2, Begin: 2500, End: 601015, Text: "次", Translation: "旧"}}
	assets, err := publish(old.SourcePath, old.Job.FileID, old.Job.ID, cues)
	if err != nil {
		t.Fatal(err)
	}
	old.Job.State, old.Job.Assets = "completed", assets
	if err := opt.Store.SaveSubtitleRecord(ctx, old); err != nil {
		t.Fatal(err)
	}
	config := opt.Config
	opt.Config = func(model string) (RuntimeConfig, error) {
		cfg, err := config(model)
		cfg.APIKey, cfg.RecognitionModel = "", ASRModel
		return cfg, err
	}
	s := Service{opt: opt}
	req := contracts.SubtitleRequest{RequestID: "translate-001", FileID: old.Job.FileID, AudioTrack: 2, TranslationModel: "configured-ai", RetranslateFromJobID: old.Job.ID}
	// A missing ASR credential and invalid video fixture must not prevent pure translation.
	job, err := s.Create(ctx, old.Job.MovieID, req)
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := s.Create(ctx, old.Job.MovieID, req); err != nil || replay.ID != job.ID {
		t.Fatal("idempotency", err)
	}
	record, err := opt.Store.SubtitleRecord(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.execute(ctx, &record); err != nil {
		t.Fatal(err)
	}
	if opt.Provider.(*fakeProvider).calls != 0 || record.Job.Completed != len(cues) || len(record.Job.Assets) != 3 {
		t.Fatalf("job: %+v", record.Job)
	}
	for i := range cues {
		cues[i].Translation = "你好"
	}
	for i, asset := range record.Job.Assets {
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(old.SourcePath), "sub", asset.Name))
		if err != nil || asset.Name == assets[i].Name || string(raw) != string(outputText(cues, i != 0, i == 2)) {
			t.Fatalf("wrong output %d: %v", i, err)
		}
	}
	// A missing checkpoint cannot silently turn this operation into a new ASR task.
	if err := s.execute(ctx, &record); err == nil || opt.Provider.(*fakeProvider).calls != 0 {
		t.Fatal("missing checkpoint triggered generation")
	}
}

func TestRetranslateRejectsMismatchedSource(t *testing.T) {
	ctx := context.Background()
	opt, r := fixture(t)
	assets, err := publish(r.SourcePath, r.Job.FileID, r.Job.ID, dialogue(2, "原文"))
	if err != nil {
		t.Fatal(err)
	}
	r.Job.State, r.Job.Assets, r.Job.RecognitionModel = "completed", assets, ASRModel
	if err := opt.Store.SaveSubtitleRecord(ctx, r); err != nil {
		t.Fatal(err)
	}
	s := Service{opt: opt}
	r.Job.RetranslateFromJobID = r.Job.ID
	for _, tc := range []string{"movie", "file", "revision", "track", "model", "modified"} {
		bad := r
		switch tc {
		case "movie":
			bad.Job.MovieID = "other"
		case "file":
			bad.Job.FileID = "other"
		case "revision":
			bad.Revision = "other"
		case "track":
			bad.AudioTrack++
		case "model":
			bad.Job.RecognitionModel = ASRModel3
		case "modified":
			path := filepath.Join(filepath.Dir(r.SourcePath), "sub", assets[0].Name)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw[0]++
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.retranslationCheckpoint(ctx, bad); err == nil {
			t.Errorf("accepted %s", tc)
		}
	}
}
