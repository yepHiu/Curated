package app

import (
	"bytes"
	"context"
	"curated-backend/internal/contracts"
	"curated-backend/internal/server"
	"encoding/json"
	"go.uber.org/zap"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSelectionHTTPToMCP(t *testing.T) {
	f := newMCPV2Fixture(t, true, true)
	ctx := context.Background()
	handler := server.NewHandler(server.Deps{Store: f.store, MCP: f.app, Logger: zap.NewNop(), Cfg: f.app.cfg}).Routes()
	request := func(method, path string, body any, key string, status int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://127.0.0.1/api/agent-selections"+path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Selection-Revoke", key)
		r.RemoteAddr = "127.0.0.1:12345"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	request("GET", "", nil, "", 200)
	actor, e := f.store.GetActorProfile(ctx, "Alice")
	if e != nil {
		t.Fatal(e)
	}
	wl, _, e := f.store.AddWishlist(ctx, "ABC-900", "")
	if e != nil {
		t.Fatal(e)
	}
	_, sid := f.rpc(t, "", "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	for _, sample := range []struct{ kind, id, key string }{{"movie", f.movie1ID, "movieId"}, {"frame", f.frameID, "frameId"}, {"comic", f.comicID, "comicId"}, {"photo", f.photoID, "photoId"}, {"actor", actor.ActorID, "actorId"}, {"wishlist", wl, "itemId"}} {
		t.Run(sample.kind, func(t *testing.T) {
			in := contracts.SelectionRequest{Kind: sample.kind, IDs: []string{sample.id}, RequestID: strings.Repeat(sample.kind, 8), RevokeKey: strings.Repeat("secret", 7)}
			var header contracts.SelectionHeader
			if err := json.Unmarshal(request("POST", "", in, "", 200), &header); err != nil {
				t.Fatal(err)
			}
			path := "/" + header.Code
			if sample.kind == "comic" || sample.kind == "photo" {
				title := "Updated title"
				var err error
				if sample.kind == "comic" {
					_, err = f.store.PatchComicBook(ctx, sample.id, contracts.PatchComicBookRequest{Title: &title})
				} else {
					_, err = f.store.PatchPhotoBook(ctx, sample.id, contracts.PatchPhotoBookRequest{Title: &title})
				}
				if err != nil {
					t.Fatal(err)
				}
				var preview contracts.SelectionPage
				if err := json.Unmarshal(request("GET", path, nil, "", 200), &preview); err != nil || len(preview.Items) != 1 || preview.Items[0].Label != title {
					t.Fatalf("preview after rename: %+v, %v", preview, err)
				}
			} else {
				request("GET", path, nil, "", 200)
			}
			args := map[string]any{"code": header.Code}
			_, out := f.callTool(t, sid, "selections_resolve", args)
			raw, _ := json.Marshal(out.Data)
			var p contracts.SelectionPage
			if json.Unmarshal(raw, &p) != nil || !out.OK || len(p.Items) != 1 || p.Items[0].Target[sample.key] != sample.id || p.Items[0].Thumbnail != "" || p.Items[0].Index != 1 {
				t.Fatalf("%+v", out)
			}
			if sample.kind == "comic" || sample.kind == "photo" {
				set := f.app.SetComicLibraryEnabled
				if sample.kind == "photo" {
					set = f.app.SetPhotoLibraryEnabled
				}
				if e := set(false); e != nil {
					t.Fatal(e)
				}
				request("GET", path, nil, "", 403)
				if _, r := f.callTool(t, sid, "selections_resolve", args); r.OK {
					t.Fatal("disabled book library")
				}
				if e := set(true); e != nil {
					t.Fatal(e)
				}
			}
			if sample.kind != "actor" && sample.kind != "movie" {
				packs := []string{"core.catalog"}
				if _, e := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{EnabledPacks: &packs}); e != nil {
					t.Fatal(e)
				}
				request("GET", path, nil, "", 403)
				_, out = f.callTool(t, sid, "selections_resolve", args)
				if out.OK {
					t.Fatal("disabled pack")
				}
				packs = []string{}
				if _, e := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{EnabledPacks: &packs}); e != nil {
					t.Fatal(e)
				}
			}
			request("DELETE", path, nil, "incorrect", 404)
			request("DELETE", path, nil, in.RevokeKey, 200)
			request("GET", path, nil, "", 404)
			_, out = f.callTool(t, sid, "selections_resolve", args)
			if out.OK {
				t.Fatal("revoked")
			}
		})
	}
	write := false
	if _, e := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{WriteEnabled: &write}); e != nil {
		t.Fatal(e)
	}
	var h contracts.SelectionHeader
	in := contracts.SelectionRequest{Kind: "movie", IDs: []string{f.movie2ID, f.movie1ID, f.fc2ID}, RequestID: strings.Repeat("read", 8), RevokeKey: strings.Repeat("k", 32)}
	if err := json.Unmarshal(request("POST", "", in, "", 200), &h); err != nil {
		t.Fatal(err)
	}
	_, out := f.callTool(t, sid, "selections_resolve", map[string]any{"code": h.Code, "offset": 1, "limit": 1})
	raw, _ := json.Marshal(out.Data)
	var page contracts.SelectionPage
	if json.Unmarshal(raw, &page) != nil || !out.OK || len(page.Items) != 1 || page.Items[0].Index != 2 || page.Items[0].Target["movieId"] != f.movie1ID || page.NextOffset == nil || *page.NextOffset != 2 {
		t.Fatal(out)
	}
	if _, r := f.callTool(t, sid, "actors_update", map[string]any{"actorId": actor.ActorID, "addTags": []string{"Denied"}}); r.OK {
		t.Fatal("read-only client wrote tags")
	}
	write = true
	if _, e := f.app.UpdateMCPSettings(contracts.PatchMCPSettingsRequest{WriteEnabled: &write}); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"actors_get", "actors_update"} {
		args := map[string]any{"actorId": actor.ActorID}
		if name == "actors_update" {
			args["addTags"] = []string{"Demo"}
		}
		if _, r := f.callTool(t, sid, name, args); !r.OK {
			t.Fatal(name, r.Error)
		}
		args["name"] = "Bob"
		if _, r := f.callTool(t, sid, name, args); r.OK {
			t.Fatal("mismatch accepted")
		}
	}
}
