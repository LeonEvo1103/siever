package provider

import (
	"context"
	"sync"
)

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type meter struct {
	mu    sync.Mutex
	total *Usage
}

type usageKey struct{}

// Track scopes token accounting to a single run, including reviews and proofs.
func Track(ctx context.Context) (context.Context, func() *Usage) {
	m := new(meter)
	return context.WithValue(ctx, usageKey{}, m), func() *Usage {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.total == nil {
			return nil
		}
		u := *m.total
		return &u
	}
}

func record(ctx context.Context, u *Usage) {
	m, _ := ctx.Value(usageKey{}).(*meter)
	if m == nil || u == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.total == nil {
		m.total = &Usage{}
	}
	m.total.InputTokens += u.InputTokens
	m.total.OutputTokens += u.OutputTokens
}

func (c Config) Defaults() Config {
	if c.Name == "codex" && c.Reasoning == "" {
		c.Reasoning = "medium"
	}
	if c.Model == "" {
		for _, s := range services {
			if s.name == c.Name {
				c.Model = s.model
				break
			}
		}
	}
	return c
}
