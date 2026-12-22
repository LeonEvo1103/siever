package polldedup

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func newMockPRServer(t *testing.T, mergedRelease <-chan struct{}) (*httptest.Server, <-chan struct{}) {
	t.Helper()
	mergedRequested := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var prs []PR
		switch r.URL.RequestURI() {
		case "/pulls?state=open":
			prs = []PR{{Number: 42, HeadSHA: "A", State: "open"}}
		case "/pulls?state=merged":
			select {
			case mergedRequested <- struct{}{}:
			default:
			}
			if mergedRelease != nil {
				select {
				case <-mergedRelease:
				case <-r.Context().Done():
					return
				}
			}
			prs = []PR{
				{Number: 42, HeadSHA: "A", State: "merged"},
				{Number: 43, HeadSHA: "B", State: "merged"},
			}
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(prs); err != nil {
			t.Errorf("writing mock response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, mergedRequested
}

// Freeze the exact interleaving where a poller sees the first task and stops
// checking. Joining the worker afterwards does not recheck the store.
func TestFakeGreen_EarlyBreakOnFirstTask(t *testing.T) {
	mergedRelease := make(chan struct{})
	srv, mergedRequested := newMockPRServer(t, mergedRelease)
	p := &Poller{BaseURL: srv.URL, Client: srv.Client(), Store: &Store{}}

	done := make(chan error, 1)
	go func() { done <- p.RunOnce(context.Background()) }()
	select {
	case <-mergedRequested:
	case err := <-done:
		t.Fatalf("cycle ended before the merged request: %v", err)
	}
	if got := len(p.Store.List()); got != 1 {
		t.Errorf("expected 1 task, got %d", got)
	}
	close(mergedRelease)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestHardened_WaitsForFullCycleAndVerifiesDedup(t *testing.T) {
	srv, mergedRequested := newMockPRServer(t, nil)
	p := &Poller{BaseURL: srv.URL, Client: srv.Client(), Store: &Store{}}
	if err := p.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mergedRequested:
	default:
		t.Fatal("merged endpoint was never requested")
	}
	want := []Task{
		{PRNumber: 42, HeadSHA: "A", Source: "open"},
		{PRNumber: 43, HeadSHA: "B", Source: "merged"},
	}
	if got := p.Store.List(); !slices.Equal(got, want) {
		t.Fatalf("expected %+v, got %d: %+v", want, len(got), got)
	}
}
