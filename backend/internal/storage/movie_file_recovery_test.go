package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storagehealth"
)

func TestFileRecovery_AllFourADR0003Scenarios(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "recovery.db")
	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	readIdent := func(p string, verified bool) ScannedFileIdentity {
		id, err := storagehealth.ReadFileIdentity(p)
		if err != nil {
			t.Fatal(err)
		}
		h, _, err := storagehealth.ComputePartialHash(p)
		if err != nil {
			t.Fatal(err)
		}
		return ScannedFileIdentity{
			Size:           id.Size,
			MtimeNS:        id.MtimeNS,
			OSFileID:       id.OSFileID,
			PartialHash:    h,
			VolumeVerified: verified,
		}
	}

	// Create CD1 and CD2 for movie ABC-500.
	cd1 := filepath.Join(root, "ABC-500-CD1.mp4")
	cd2 := filepath.Join(root, "ABC-500-CD2.mp4")
	if err := os.WriteFile(cd1, []byte("VIDEO-CONTENT-PART-1-UNIQUE-DATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cd2, []byte("VIDEO-CONTENT-PART-2-UNIQUE-DATA"), 0o644); err != nil {
		t.Fatal(err)
	}

	out1, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: cd1, Number: "ABC-500"}, readIdent(cd1, true))
	if err != nil {
		t.Fatal(err)
	}
	out2, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: cd2, Number: "ABC-500"}, readIdent(cd2, true))
	if err != nil {
		t.Fatal(err)
	}
	cd1ID, cd2ID, movieID := out1.FileID, out2.FileID, out1.MovieID

	// Record watch progress on CD2.
	if err := store.UpsertPlaybackProgress(contracts.WithMovieFileSelection(ctx, cd2ID), movieID, 321.5, 1800); err != nil {
		t.Fatal(err)
	}

	// Scenario 1: Offline / volume mismatch / incomplete walk -> ZERO files marked vanished.
	seenOnlyCD1 := map[string]struct{}{filepath.Clean(cd1): {}}
	if n, err := store.ReconcileMissingFilesUnderRoot(ctx, root, seenOnlyCD1, false, true, true); err != nil || n != 0 {
		t.Fatalf("offline root must mark 0 vanished, got n=%d err=%v", n, err)
	}
	if n, err := store.ReconcileMissingFilesUnderRoot(ctx, root, seenOnlyCD1, true, false, true); err != nil || n != 0 {
		t.Fatalf("unverified volume must mark 0 vanished, got n=%d err=%v", n, err)
	}
	if n, err := store.ReconcileMissingFilesUnderRoot(ctx, root, seenOnlyCD1, true, true, false); err != nil || n != 0 {
		t.Fatalf("incomplete walk must mark 0 vanished, got n=%d err=%v", n, err)
	}

	// Scenario 2: Delete CD2 on online verified root -> ONLY CD2 vanished; CD1 remains playable; CD2 progress preserved across restart!
	cd2Renamed := filepath.Join(root, "ABC-500-CD2-renamed.mp4")
	if err := os.Rename(cd2, cd2Renamed); err != nil {
		t.Fatal(err)
	}
	if n, err := store.ReconcileMissingFilesUnderRoot(ctx, root, seenOnlyCD1, true, true, true); err != nil || n != 1 {
		t.Fatalf("expected 1 vanished (CD2), got n=%d err=%v", n, err)
	}

	// Explicit playback of CD2 must fail with ErrMovieFileVanished; default playback falls back to CD1!
	if _, err := store.GetMoviePlaybackDetail(contracts.WithMovieFileSelection(ctx, cd2ID), movieID); !errors.Is(err, contracts.ErrMovieFileVanished) {
		t.Fatalf("expected ErrMovieFileVanished for CD2, got %v", err)
	}
	pb, err := store.GetMoviePlaybackDetail(ctx, movieID)
	if err != nil || pb.SelectedFileID != cd1ID {
		t.Fatalf("expected fallback to CD1 (%s), got %q err=%v", cd1ID, pb.SelectedFileID, err)
	}

	// Scenario 3: Same-volume external rename -> auto-relocates keeping original cd2ID + progress, idempotent on repeat scan!
	reloc, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: cd2Renamed, Number: "ABC-500"}, readIdent(cd2Renamed, true))
	if err != nil {
		t.Fatal(err)
	}
	if reloc.FileID != cd2ID || reloc.RelocatedFrom != cd2 {
		t.Fatalf("expected auto-relocate to keep file_id %s from %s, got %+v", cd2ID, cd2, reloc)
	}
	prog, err := store.GetPlaybackProgress(contracts.WithMovieFileSelection(ctx, cd2ID), movieID)
	if err != nil || prog == nil || prog.PositionSec != 321.5 {
		t.Fatalf("expected CD2 progress 321.5 preserved, got %+v err=%v", prog, err)
	}
	// Repeat scan is idempotent (no duplicate file rows).
	if _, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: cd2Renamed, Number: "ABC-500"}, readIdent(cd2Renamed, true)); err != nil {
		t.Fatal(err)
	}
	files, err := store.ListMovieFiles(ctx, movieID, "ABC-500")
	if err != nil || len(files) != 2 {
		t.Fatalf("expected 2 movie files after repeat scan, got %+v err=%v", files, err)
	}

	// Scenario 4: Same path replaced by a DIFFERENT cut -> archives vanished record under original_location, creates manual candidate; reject preserves both; confirm fails if candidate disappears!
	if err := os.Remove(cd2Renamed); err != nil {
		t.Fatal(err)
	}
	if n, err := store.ReconcileMissingFilesUnderRoot(ctx, root, seenOnlyCD1, true, true, true); err != nil || n != 1 {
		t.Fatalf("expected 1 vanished again, got n=%d err=%v", n, err)
	}
	if err := os.WriteFile(cd2Renamed, []byte("DIFFERENT-DIRECTORS-CUT-LONGER-BYTES-999"), 0o644); err != nil {
		t.Fatal(err)
	}
	replaced, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: cd2Renamed, Number: "ABC-500"}, readIdent(cd2Renamed, true))
	if err != nil {
		t.Fatal(err)
	}
	if replaced.FileID == cd2ID || replaced.CandidateCount != 1 {
		t.Fatalf("expected distinct new file + 1 pending candidate, got %+v", replaced)
	}

	snap, err := store.GetFileRecoverySnapshot(ctx)
	if err != nil || len(snap.Candidates) != 1 || snap.Candidates[0].MatchKind != "same_path_changed" {
		t.Fatalf("unexpected recovery snapshot: %+v err=%v", snap, err)
	}
	candID := snap.Candidates[0].ID

	// Reject keeps both records separate.
	if err := store.RejectFileRecoveryCandidate(ctx, candID); err != nil {
		t.Fatalf("reject candidate: %v", err)
	}
	snapAfter, err := store.GetFileRecoverySnapshot(ctx)
	if err != nil || len(snapAfter.VanishedFiles) != 1 || snapAfter.Candidates[0].Status != "rejected" {
		t.Fatalf("expected vanished file retained and candidate rejected: %+v err=%v", snapAfter, err)
	}

	// Confirm fails safely when candidate file disappears before applying!
	cand2Path := filepath.Join(root, "ABC-500-CD2-alt.mp4")
	if err := os.WriteFile(cand2Path, []byte("ALT-VERSION-CONTENT-5555"), 0o644); err != nil {
		t.Fatal(err)
	}
	altOut, err := store.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Path: cand2Path, Number: "ABC-500"}, readIdent(cand2Path, false))
	if err != nil || altOut.CandidateCount != 1 {
		t.Fatalf("expected code_candidate for unverified volume alt file, got %+v err=%v", altOut, err)
	}
	snap2, err := store.GetFileRecoverySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var pendingID string
	for _, c := range snap2.Candidates {
		if c.Status == "pending" {
			pendingID = c.ID
		}
	}
	if err := os.Remove(cand2Path); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ConfirmFileRecoveryCandidate(ctx, pendingID); !errors.Is(err, ErrRecoveryCandidateInvalid) {
		t.Fatalf("expected ErrRecoveryCandidateInvalid when file gone before confirm, got %v", err)
	}
}
