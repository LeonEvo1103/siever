package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"siever/internal/cli"
	"siever/internal/filter"
	"siever/internal/mutant"
	"siever/internal/proof"
	"siever/internal/runner"
)

// Exercise the strict HTTP contract without contacting a model. The unchanged
// companion must reach all three requests even for a one-line diff.
func TestDiffPromptsAndUsage(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		t.Run(lang, func(t *testing.T) {
			dir := repository(t)
			git(t, dir, "switch", "-qc", "feature")
			write(t, dir, "pkg/policy.go", strings.Replace(policy, "n + 2", "n + 5", 1))
			git(t, dir, "commit", "-qam", "new fee")
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Messages []struct{ Content string }
					Format   struct {
						Schema struct {
							Name   string
							Strict bool
						} `json:"json_schema"`
					} `json:"response_format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) != 1 {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				prompt := request.Messages[0].Content
				var in mutant.Input
				if err := json.Unmarshal([]byte(prompt[strings.LastIndex(prompt, "\n")+1:]), &in); err != nil {
					t.Error(err)
				}
				if !request.Format.Schema.Strict || !strings.Contains(prompt, mutant.Language(lang)) || in.Lang != lang || len(in.Tests) != 1 || in.Tests[0].Code != policyTests {
					t.Error("missing language or test evidence", prompt)
				}
				if len(in.Sources) != 1 || in.Sources[0].First != 7 || !strings.HasPrefix(in.Sources[0].Code, "func Fee") || len(in.Sources[0].Changed) != 1 || in.Sources[0].Changed[0] != [2]int{8, 8} {
					t.Error(in.Sources)
				}
				calls.Add(1)
				var response any
				switch request.Format.Schema.Name {
				case "mutants":
					if !strings.Contains(prompt, mutant.Evidence) {
						t.Error("missing anti-gaming instruction")
					}
					response = map[string]any{"mutants": []mutant.Mutant{patch("n + 5", "n + 6"), patch("n + 5", "5 + n")}}
				case "reviews":
					response = map[string]any{"reviews": []filter.Review{{ID: 1, Reason: "fee increased", Trigger: "Fee(0)", MissingTest: "Check exact fee"}, {ID: 2, Equivalent: true, Reason: "commutative"}}}
				case "proof":
					response = proof.Patch{Op: "create", File: "../escape_test.go", Code: "bad"}
				default:
					t.Error(request.Format.Schema.Name)
				}
				content, err := json.Marshal(response)
				if err != nil {
					t.Error(err)
				}
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}}}, "usage": map[string]int{"prompt_tokens": 40, "completion_tokens": 10}})
			}))
			defer srv.Close()
			t.Setenv("OPENAI_API_KEY", "fixture")
			t.Setenv("OPENAI_BASE_URL", srv.URL)
			var out, stderr bytes.Buffer
			args := []string{"diff", "--repo", dir, "--provider", "openai", "--format", "json", "--prove", "--reasoning", "high"}
			if lang == "zh" {
				args = append(args, "--lang", lang)
			}
			if code := cli.Run(t.Context(), args, &out, &stderr); code != 0 {
				t.Fatal(code, stderr.String())
			}
			var rep runner.Report
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatal(err)
			}
			checkOutcomes(t, rep, runner.Survived, runner.Equivalent)
			if calls.Load() != 3 || rep.Usage == nil || rep.Usage.InputTokens != 120 || rep.Usage.OutputTokens != 30 || rep.Model != "gpt-5-mini" || rep.Lang != lang || rep.Reasoning != "high" || rep.Results[0].Proof == nil || rep.Results[0].Proof.Status != proof.Rejected || rep.Results[1].Proof != nil {
				t.Fatal(calls.Load(), out.String())
			}
		})
	}
}
