package opencode

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Exercise two native sessions on the same subprocess. Keep one request in flight
// while cancelling the other, then complete the surviving session normally.
func TestSharedServiceSessionCancellation(t *testing.T) {
	var sessions Sessions
	defer sessions.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	type leg struct {
		s       *Session
		started chan struct{}
		finish  chan struct{}
		done    chan error
	}
	start := func(ctx context.Context, name string) *leg {
		l := &leg{s: sessions.New(), started: make(chan struct{}), finish: make(chan struct{}), done: make(chan error, 1)}
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(l.started)
			select {
			case <-r.Context().Done():
				return
			case <-l.finish:
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%q},\"finish_reason\":null}]}\n\ndata: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", name)
		})
		go func() {
			answer, err := l.s.Run(ctx, name, "Return the supplied text.", "", nil, handler, func(string) {})
			if err == nil && answer != name {
				err = fmt.Errorf("unexpected answer %q", answer)
			}
			l.done <- err
		}()
		return l
	}
	firstCtx, stop := context.WithCancel(ctx)
	defer stop()
	a := start(firstCtx, "first")
	b := start(ctx, "second")
	for _, l := range []*leg{a, b} {
		select {
		case <-l.started:
		case err := <-l.done:
			t.Fatalf("session failed: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if a.s.service != b.s.service || a.s.id == b.s.id {
		t.Fatal("expected distinct sessions in one service")
	}
	stop()
	if err := <-a.done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled session: %v", err)
	}
	id := a.s.id
	svc := a.s.service
	a.s.Discard()
	if resp, err := svc.request(ctx, "GET", "/api/session/"+id, nil); err == nil {
		resp.Body.Close()
		t.Error("discarded history still exists")
	}
	close(b.finish)
	if err := <-b.done; err != nil {
		t.Fatal(err)
	}
	b.s.Discard()
	select {
	case <-svc.exited:
	default:
		t.Error("last lease left the process alive")
	}
}
