// Package polldedup is a minimal, sanitized case study demonstrating how an
// early-exit polling test stays green when production deduplication breaks,
// and how a deterministic barrier + 3x Red-Green fault proof catches it.
package polldedup

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// PR represents a minimal pull request returned by an upstream API.
type PR struct {
	Number  int    `json:"number"`
	HeadSHA string `json:"head_sha"`
	State   string `json:"state"`
}

// Task records an enqueued review task.
type Task struct {
	PRNumber int
	HeadSHA  string
	Source   string
}

// Store is an in-memory task store protected by a mutex.
type Store struct {
	mu    sync.Mutex
	tasks []Task
}

func (s *Store) HasHead(prNumber int, headSHA string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tasks {
		if t.PRNumber == prNumber && t.HeadSHA == headSHA {
			return true
		}
	}
	return false
}

func (s *Store) Enqueue(t Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks = append(s.tasks, t)
}

func (s *Store) List() []Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Task, len(s.tasks))
	copy(out, s.tasks)
	return out
}

// Poller runs a two-phase poll cycle: open PRs first, then merged PRs.
type Poller struct {
	BaseURL     string
	Client      *http.Client
	Store       *Store
	OnCycleDone func() // optional deterministic observation hook for callers
}

func (p *Poller) fetch(ctx context.Context, path string) ([]PR, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var prs []PR
	if err := json.NewDecoder(resp.Body).Decode(&prs); err != nil {
		return nil, err
	}
	return prs, nil
}

// RunOnce executes phase 1 (open PRs) followed by phase 2 (merged PRs).
func (p *Poller) RunOnce(ctx context.Context) error {
	openPRs, err := p.fetch(ctx, "/pulls?state=open")
	if err != nil {
		return err
	}
	for _, pr := range openPRs {
		if !p.Store.HasHead(pr.Number, pr.HeadSHA) {
			p.Store.Enqueue(Task{PRNumber: pr.Number, HeadSHA: pr.HeadSHA, Source: "open"})
		}
	}

	mergedPRs, err := p.fetch(ctx, "/pulls?state=merged")
	if err != nil {
		return err
	}
	for _, pr := range mergedPRs {
		// Guard under test: skip already-ingested head SHA from the open phase.
		if p.Store.HasHead(pr.Number, pr.HeadSHA) {
			continue
		}
		p.Store.Enqueue(Task{PRNumber: pr.Number, HeadSHA: pr.HeadSHA, Source: "merged"})
	}
	if p.OnCycleDone != nil {
		p.OnCycleDone()
	}
	return nil
}

// Start runs a background polling loop until ctx is canceled.
func (p *Poller) Start(ctx context.Context, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		_ = p.RunOnce(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = p.RunOnce(ctx)
			}
		}
	}()
}
