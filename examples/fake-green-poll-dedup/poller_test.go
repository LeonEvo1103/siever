package polldedup

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newMockPRServer(t *testing.T, mergedDelay time.Duration) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RawQuery {
		case "state=open":
			_ = json.NewEncoder(w).Encode([]PR{{Number: 42, HeadSHA: "abc123", State: "open"}})
		case "state=merged":
			if mergedDelay > 0 {
				time.Sleep(mergedDelay)
			}
			_ = json.NewEncoder(w).Encode([]PR{{Number: 42, HeadSHA: "abc123", State: "merged"}})
		default:
			http.NotFound(w, r)
		}
	}))
}

// TestFakeGreen_EarlyBreakOnFirstTask demonstrates a classic fake-green test:
// it polls until len(tasks) == 1 and breaks immediately after phase 1 (open),
// BEFORE phase 2 (merged) even finishes. Deleting the merged-phase dedup guard
// in poller.go leaves this test PASSING 3/3!
func TestFakeGreen_EarlyBreakOnFirstTask(t *testing.T) {
	srv := newMockPRServer(t, 40*time.Millisecond)
	defer srv.Close()

	store := &Store{}
	p := &Poller{BaseURL: srv.URL, Client: srv.Client(), Store: store}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx, 500*time.Millisecond)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(store.List()) == 1 {
			break // FAKE GREEN: exits right after phase 1 before merged dedup runs!
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := len(store.List()); got != 1 {
		t.Fatalf("expected 1 task, got %d", got)
	}
}

// TestHardened_WaitsForFullCycleAndVerifiesDedup waits deterministically for
// the full two-phase cycle (open + merged) to complete before asserting task
// uniqueness. Deleting the merged-phase dedup guard makes this test FAIL 3/3.
func TestHardened_WaitsForFullCycleAndVerifiesDedup(t *testing.T) {
	srv := newMockPRServer(t, 40*time.Millisecond)
	defer srv.Close()

	store := &Store{}
	cycleDone := make(chan struct{}, 1)
	p := &Poller{
		BaseURL: srv.URL,
		Client:  srv.Client(),
		Store:   store,
		OnCycleDone: func() {
			select {
			case cycleDone <- struct{}{}:
			default:
			}
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx, 500*time.Millisecond)

	select {
	case <-cycleDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for full open+merged poll cycle")
	}

	tasks := store.List()
	if len(tasks) != 1 {
		t.Fatalf("expected exactly 1 deduplicated task after full open+merged cycle, got %d: %+v", len(tasks), tasks)
	}
	if tasks[0].Source != "open" || tasks[0].HeadSHA != "abc123" {
		t.Fatalf("unexpected task record: %+v", tasks[0])
	}
}
