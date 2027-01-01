package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"curated-backend/internal/contracts"
)

// TestPhotoActorMatches 区分演员全名、历史别名、相似名、短名、冲突和未确认资料。
func TestPhotoActorMatches(t *testing.T) {
	s := newActorMergeTestStore(t)
	ctx := context.Background()
	actor := seedActorMergeActor(t, s, "Aoi Sora", actorMergeFields(nil))
	seedActorMergeActor(t, s, "小星", actorMergeFields(nil))
	seedActorMergeActor(t, s, "Yuki", actorMergeFields(nil))
	seedActorMergeActor(t, s, "ＹＵＫＩ", actorMergeFields(nil))
	if _, err := s.db.Exec(`INSERT INTO actor_aliases(canonical_actor_id,alias,normalized_alias,created_at,updated_at) VALUES(?, '青井空','青井空','','')`, actor); err != nil {
		t.Fatal(err)
	}
	models := []contracts.BookCredit{{Name: "ＡＯＩ　Sora"}, {Name: "青井空"}, {Name: "小星"}, {Name: "yuki"}, {Name: "Aoi"}, {Name: "青井空写真集"}}
	book, err := s.UpsertPhotoBook(ctx, PhotoBookUpsert{Location: "test.cbz", Title: "test"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(contracts.BookMetadata{Models: models})
	if _, err = s.db.Exec(`UPDATE photo_books SET metadata_json=? WHERE id=?`, string(raw), book.ID); err != nil {
		t.Fatal(err)
	}
	page, err := s.BackfillPhotoLinks(ctx, "")
	if err != nil || page.Linked != 3 {
		t.Fatal(page, err)
	}
	got, err := s.PhotoActorLinks(ctx, book.ID)
	want := map[string]string{"ＡＯＩ　Sora": "Aoi Sora", "青井空": "Aoi Sora", "小星": "小星"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	req := contracts.ListPhotoBooksRequest{ActorID: fmt.Sprint(actor)}
	list, err := s.ListPhotoBooks(ctx, req)
	if err != nil || list.Total != 1 {
		t.Fatal(list, err)
	}
	sub := contracts.CurationSubject{PhotoID: book.ID, Model: "青井空"}
	h, err := s.CurationHistory(ctx, sub, 0)
	if err != nil || len(h.Changes) != 1 || h.Current.ActorID != req.ActorID {
		t.Fatal(h, err)
	}
	undo := contracts.CurationEdit{CurationSubject: sub, Head: &h.Head, RestoreID: h.Head, Side: "before"}
	if err = s.EditCuration(ctx, undo); err != nil {
		t.Fatal(err)
	}
	if err = s.EditCuration(ctx, undo); err != ErrAIWriteConflict {
		t.Fatal(err)
	}
	page, err = s.BackfillPhotoLinks(ctx, "")
	if err != nil || page.Linked != 0 {
		t.Fatal(page, err)
	}
	got, err = s.PhotoActorLinks(ctx, book.ID)
	if err != nil || len(got) != 2 || got["青井空"] != "" {
		t.Fatal(got, err)
	}
}
