package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"curated-backend/internal/llm"
)

func TestTopicRetryCancellation(t *testing.T) {
	for _, phase := range []string{"before request", "with response", "during backoff"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				calls, want := 0, 1
				if phase == "before request" {
					cancel()
					want = 0
				}
				done := make(chan error, 1)
				go func() {
					_, err := retryTopicRequest(ctx, func() (string, error) {
						calls++
						if phase == "with response" {
							cancel()
						}
						return "", &llm.HTTPError{Status: 429}
					})
					done <- err
				}()
				// Wait until the retry is sleeping, without relying on wall time.
				synctest.Wait()
				cancel()
				if err := <-done; !errors.Is(err, context.Canceled) || calls != want {
					t.Fatalf("calls=%d want=%d err=%v", calls, want, err)
				}
			})
		})
	}
}
