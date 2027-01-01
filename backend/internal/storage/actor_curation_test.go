package storage

import (
	"testing"
	"time"

	"curated-backend/internal/contracts"
)

func TestActorCurationMCPAndManual(t *testing.T) {
	ctx := t.Context()
	s := openMCPSnapshotTestStore(t)
	movie, _, photo, name := seedMCPSnapshotFixtures(t, s)
	if _, err := s.db.Exec(`INSERT INTO movie_actors(movie_id,actor_id) SELECT ?,id FROM actors`, movie); err != nil {
		t.Fatal(err)
	}
	sub := contracts.CurationSubject{Name: name}
	tags := []string{"A", "B"}
	for range 2 {
		if err := s.ReplaceActorUserTagsByName(ctx, name, tags); err != nil {
			t.Fatal(err)
		}
	}
	opts, err := s.ActorTagOptions(ctx)
	if err != nil || len(opts) != 2 || opts[0].Count != 1 {
		t.Fatal(opts, err)
	}
	for _, tc := range []struct {
		tag   string
		count int
	}{{"A", 1}, {"C", 0}} {
		list, err := s.ListActors(ctx, contracts.ListActorsRequest{ActorTags: []string{"B", tc.tag}, Q: "Alice"})
		if err != nil || list.Total != tc.count {
			t.Fatal(list, err)
		}
	}
	batch, err := s.CreateMCPSnapshotBatch(ctx, "actor-test", "updates")
	if err != nil {
		t.Fatal(err)
	}
	w := MCPSnapshotWriteContext{SessionID: "actor-test", BatchID: batch.ID, ToolName: "actors_update", MaxWritesInBatch: 10}
	if _, err = s.MCPSnapshotUpdateActorData(ctx, w, MCPActorDataPatch{Name: name, AddTags: []string{"C"}}); err != nil {
		t.Fatal(err)
	}
	h, err := s.CurationHistory(ctx, sub, 0)
	if err != nil || len(h.Changes) != 2 || h.Changes[0].Source != "mcp" || len(h.Current.Tags) != 3 {
		t.Fatal(h, err)
	}
	w.ToolName = "photos_update"
	if _, err = s.MCPSnapshotUpdateBookMetadata(ctx, w, "photo", photo, nil, &contracts.BookMetadata{Models: []contracts.BookCredit{{Name: name}}}); err != nil {
		t.Fatal(err)
	}
	links, err := s.PhotoActorLinks(ctx, photo)
	if err != nil || links[name] != name {
		t.Fatal(links, err)
	}
	if _, err = s.RevertMCPSnapshotBatch(ctx, batch.ID, "batch", false); err != nil {
		t.Fatal(err)
	}
	links, err = s.PhotoActorLinks(ctx, photo)
	if err != nil || len(links) != 0 {
		t.Fatal(links, err)
	}
	h, err = s.CurationHistory(ctx, sub, 0)
	if err != nil || len(h.Changes) != 3 || h.Changes[0].Source != "mcpRestore" || len(h.Current.Tags) != 2 {
		t.Fatal(h, err)
	}
	if err = s.EditCuration(ctx, contracts.CurationEdit{CurationSubject: sub, Head: &h.Head, RestoreID: h.Changes[2].ID, Side: "before"}); err != nil {
		t.Fatal(err)
	}
	h, err = s.CurationHistory(ctx, sub, 0)
	if err != nil || len(h.Current.Tags) != 0 || len(h.Changes) != 4 {
		t.Fatal(h, err)
	}
}

func TestActorCurationMerge(t *testing.T) {
	ctx := t.Context()
	s := newActorMergeTestStore(t)
	source := seedActorMergeActor(t, s, "Source", actorMergeFields(nil))
	seedActorMergeActor(t, s, "Target", actorMergeFields(nil))
	b, err := s.UpsertPhotoBook(ctx, PhotoBookUpsert{Location: "test.cbz"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE photo_books SET metadata_json='{"models":[{"name":"model"}]}' WHERE id=?`, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO photo_model_actors VALUES(?,?,?)`, b.ID, "model", source); err != nil {
		t.Fatal(err)
	}
	pre, err := s.PreviewActorMerge(ctx, contracts.ActorMergePreviewRequest{SourceName: "Source", TargetName: "Target"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ApplyActorMerge(ctx, contracts.ApplyActorMergeRequest{SourceName: "Source", TargetName: "Target", PreviewToken: pre.PreviewToken, Confirm: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.PhotoActorLinks(ctx, b.ID)
	if err != nil || got["model"] != "Target" {
		t.Fatal(got, err)
	}
}
