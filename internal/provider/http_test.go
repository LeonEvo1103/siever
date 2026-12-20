package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"siever/internal/mutant"
)

func TestHTTPAdapters(t *testing.T) {
	for _, name := range []string{"openai", "deepseek", "ollama", "openrouter", "anthropic"} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("expected JSON POST")
				}
				var data struct {
					Model    string
					Messages []struct{ Role, Content string }
					Effort   string `json:"reasoning_effort"`
					Format   struct {
						Type   string
						Schema struct {
							Name   string
							Strict bool
							Schema json.RawMessage
						} `json:"json_schema"`
					} `json:"response_format"`
					MaxTokens int `json:"max_tokens"`
				}
				if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
					t.Error(err)
					return
				}
				if data.Model != "test-model" || len(data.Messages) != 1 || data.Messages[0].Content != "prompt" || data.Messages[0].Role != "user" {
					t.Error("wrong messages or model")
				}
				if name == "anthropic" {
					if r.URL.Path != "/v1/messages" || r.Header.Get("anthropic-version") != "2023-06-01" || r.Header.Get("x-api-key") != "fixture" || data.MaxTokens <= 0 {
						t.Error("bad messages request")
					}
					fmt.Fprint(w, `{"content":[{"type":"thinking","text":"ignore"},{"type":"text","text":"{\"mutants\":[]}" }]}`)
					return
				}
				if r.URL.Path != "/v1/chat/completions" {
					t.Error(r.URL.Path)
				}
				wantAuth := "Bearer fixture"
				if name == "ollama" {
					wantAuth = ""
				}
				if r.Header.Get("Authorization") != wantAuth {
					t.Error("incorrect authentication")
				}
				if name == "openai" || name == "openrouter" {
					if data.Format.Type != "json_schema" || !data.Format.Schema.Strict || data.Format.Schema.Name != "mutants" || !json.Valid(data.Format.Schema.Schema) {
						t.Error("missing strict schema")
					}
				} else if data.Format.Type != "json_object" {
					t.Error("expected JSON mode")
				}
				if (name == "openai") != (data.Effort == "high") {
					t.Error("incorrect reasoning effort")
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"mutants\":[]}"}}]}`)
			}))
			defer srv.Close()
			key := "fixture"
			if name == "ollama" {
				key = ""
			}
			t.Setenv(strings.ToUpper(name)+"_API_KEY", key)
			t.Setenv(strings.ToUpper(name)+"_BASE_URL", srv.URL+"/v1/")
			p, err := New(Config{Name: name, Model: "test-model", Reasoning: "high"})
			if err != nil {
				t.Fatal(err)
			}
			var out struct{ Mutants []mutant.Mutant }
			err = Ask(t.Context(), p, Request{"mutants", "prompt", mutant.Schema}, &out)
			if err != nil || out.Mutants == nil {
				t.Fatal(err)
			}
		})
	}
}

func TestHTTPFailures(t *testing.T) {
	for _, status := range []int{200, 401, 429, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"error":"private diagnostic"}`)
		}))
		t.Setenv("OPENAI_BASE_URL", srv.URL)
		t.Setenv("OPENAI_API_KEY", "fixture")
		p, err := New(Config{Name: "openai"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Complete(t.Context(), Request{"mutants", "prompt", mutant.Schema})
		if err == nil || strings.Contains(err.Error(), "private diagnostic") {
			t.Fatal("invalid error redaction")
		}
		srv.Close()
	}
}

func TestProviderDetection(t *testing.T) {
	for _, s := range services {
		t.Setenv(s.key, "")
	}
	t.Setenv("OLLAMA_HOST", "")
	t.Setenv("OLLAMA_BASE_URL", "")
	t.Setenv("PATH", t.TempDir())
	if Auto() != "" {
		t.Fatal("unexpected auto provider")
	}
	for _, name := range []string{"unknown", "claude", "codex", "openai", "anthropic", "deepseek", "openrouter", ""} {
		if _, err := New(Config{Name: name}); err == nil {
			t.Errorf("expected error for %q", name)
		}
	}
	t.Setenv("OLLAMA_HOST", "localhost:11434")
	if Auto() != "ollama" {
		t.Fatal(Auto())
	}
	t.Setenv("DEEPSEEK_API_KEY", "fixture")
	if Auto() != "deepseek" {
		t.Fatal(Auto())
	}
}

type canned string

func (c canned) Complete(context.Context, Request) (json.RawMessage, error) {
	return json.RawMessage(c), nil
}

func TestRejectMalformedModelJSON(t *testing.T) {
	req := Request{"mutants", "", mutant.Schema}
	for _, raw := range []string{`{}`, `null`, `{"mutants":null}`, `{"mutants":[],"extra":1}`, `{"mutants":[{}]}`, `{"mutants":[]} trailing`, `{"mutants":"string"}`} {
		if err := Ask(t.Context(), canned(raw), req, &struct{ Mutants []mutant.Mutant }{}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
