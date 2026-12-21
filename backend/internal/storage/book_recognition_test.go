package storage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestBookRecognitionIndex 只用当前可见作品统计署名，不把其它作品或演员主名带入识别输入。
func TestBookRecognitionIndex(t *testing.T) {
	s := newActorMergeTestStore(t)
	ctx := context.Background()
	for i, title := range []string{"(C101) [雨社 (星野澪)] 春", "[雨社 (星野澪)] 秋", "[雨社 (星野澪)] 冬"} {
		b, err := s.UpsertComicBook(ctx, ComicBookUpsert{Title: title, Location: title + ".zip", PageCount: 1})
		if err != nil {
			t.Fatal(err)
		}
		if i != 1 {
			if _, err = s.db.Exec(`UPDATE comic_books SET detached=?,metadata_json=? WHERE id=?`, i == 2, `{"authors":[{"name":"星野澪"}],"circles":[{"name":"雨社"}]}`, b.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	actor := seedActorMergeActor(t, s, "Unrelated Canonical", actorMergeFields(nil))
	if _, err := s.db.Exec(`INSERT INTO actor_aliases(canonical_actor_id,alias,normalized_alias,created_at,updated_at) VALUES(?, '星野澪','星野澪','','')`, actor); err != nil {
		t.Fatal(err)
	}
	seedActorMergeActor(t, s, "星野", actorMergeFields(nil))
	seedActorMergeActor(t, s, "夏野空", actorMergeFields(nil))
	comic, err := s.NewBookRecognitionIndex(ctx, "comic")
	if err != nil {
		t.Fatal(err)
	}
	h := comic.HintsFor("[雨社 (星野澪)] 秋", "")
	if h.Prefix != "[雨社 (星野澪)]" || h.PrefixBooks != 2 || len(h.Names) != 2 || h.Names[0].AuthorBooks != 1 || h.Names[1].CircleBooks != 1 || h.Names[0].ActorNameMatch {
		t.Fatalf("unexpected comic hints: %+v", h)
	}
	photo, err := s.NewBookRecognitionIndex(ctx, "photo")
	if err != nil {
		t.Fatal(err)
	}
	h = photo.HintsFor("星野澪写真集「秋」", "夏野空.zip")
	if h.Prefix != "" || len(h.Names) != 2 || !h.Names[0].ActorNameMatch || !h.Names[1].ActorNameMatch {
		t.Fatalf("unexpected photo hints: %+v", h)
	}
	raw, _ := json.Marshal(h)
	if strings.Contains(string(raw), "Canonical") || strings.Contains(string(raw), "authorBooks") {
		t.Fatalf("unrelated data leaked: %s", raw)
	}
}
