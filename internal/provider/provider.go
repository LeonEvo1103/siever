// Package provider adapts subscription CLIs and HTTP APIs to a JSON-only contract.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Provider interface {
	Complete(ctx context.Context, request Request) (json.RawMessage, error)
}

type Request struct {
	Name   string
	Prompt string
	Schema json.RawMessage
}

type Config struct {
	Name, Model, Reasoning, Root string
}

type Status struct {
	Name      string
	Available bool
	Source    string
}

var services = []struct{ name, key, url, model string }{
	{"openai", "OPENAI_API_KEY", "https://api.openai.com/v1", "gpt-5-mini"},
	{"anthropic", "ANTHROPIC_API_KEY", "https://api.anthropic.com", "claude-sonnet-4-6"},
	{"deepseek", "DEEPSEEK_API_KEY", "https://api.deepseek.com", "deepseek-chat"},
	{"openrouter", "OPENROUTER_API_KEY", "https://openrouter.ai/api/v1", "openai/gpt-5-mini"},
	{"ollama", "OLLAMA_API_KEY", "http://localhost:11434/v1", "qwen2.5-coder:7b"},
}

func Detect() []Status {
	var out []Status
	for _, s := range services {
		if s.name != "ollama" {
			out = append(out, Status{s.name, os.Getenv(s.key) != "", s.key})
		}
	}
	for _, cli := range []string{"codex", "claude", "ollama"} {
		_, err := exec.LookPath(cli)
		st := Status{cli, err == nil, "PATH"}
		if cli == "ollama" && (os.Getenv("OLLAMA_BASE_URL") != "" || os.Getenv("OLLAMA_HOST") != "") {
			st.Available, st.Source = true, "environment"
		}
		out = append(out, st)
	}
	return out
}

func Auto() string {
	for _, s := range Detect() {
		if s.Available {
			return s.Name
		}
	}
	return ""
}

func New(cfg Config) (Provider, error) {
	switch cfg.Name {
	case "":
		return nil, errors.New("no provider detected; run siever doctor or set --provider")
	case "mock":
		return Mock{Fixture: os.Getenv("SIEVER_MOCK_FILE")}, nil
	case "codex", "claude":
		if _, err := exec.LookPath(cfg.Name); err != nil {
			return nil, err
		}
		return local{cfg}, nil
	}
	for _, s := range services {
		if cfg.Name != s.name {
			continue
		}
		key := os.Getenv(s.key)
		if key == "" && cfg.Name != "ollama" {
			return nil, fmt.Errorf("%s requires %s", cfg.Name, s.key)
		}
		base := strings.TrimRight(os.Getenv(strings.ToUpper(s.name)+"_BASE_URL"), "/")
		if base == "" && s.name == "ollama" {
			if host := os.Getenv("OLLAMA_HOST"); host != "" {
				if !strings.Contains(host, "://") {
					host = "http://" + host
				}
				base = strings.TrimRight(host, "/") + "/v1"
			}
		}
		if base == "" {
			base = s.url
		}
		if cfg.Model == "" {
			cfg.Model = s.model
		}
		client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		return &remote{Config: cfg, base: base, key: key, client: client}, nil
	}
	return nil, fmt.Errorf("unknown provider %q", cfg.Name)
}

// Ask enforces the same response contract even for providers without native schemas.
func Ask(ctx context.Context, p Provider, req Request, dst any) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	raw, err := p.Complete(ctx, req)
	if err != nil {
		return err
	}
	raw = bytes.TrimSpace(raw)
	if bytes.HasPrefix(raw, []byte("```")) && bytes.HasSuffix(raw, []byte("```")) {
		if _, rest, ok := bytes.Cut(raw, []byte("\n")); ok {
			raw = bytes.TrimSpace(bytes.TrimSuffix(rest, []byte("```")))
		}
	}
	var schema shape
	if err := json.Unmarshal(req.Schema, &schema); err != nil {
		return err
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if err := schema.check(req.Name, data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
