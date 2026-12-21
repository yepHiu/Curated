package storage

import (
	"context"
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
	got, err := s.PhotoActorMatches(ctx, models)
	want := map[string]string{"ＡＯＩ　Sora": "Aoi Sora", "青井空": "Aoi Sora"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("matches=%v, err=%v", got, err)
	}
	if got, err = s.PhotoActorMatches(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty credits=%v, err=%v", got, err)
	}
}
