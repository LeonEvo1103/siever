package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"siever/internal/process"
)

type local struct{ Config }

func (l local) Complete(ctx context.Context, req Request) (json.RawMessage, error) {
	if l.Name == "claude" {
		args := []string{"-p", "--output-format", "json", "--tools", "", "--no-session-persistence"}
		if l.Model != "" {
			args = append(args, "--model", l.Model)
		}
		raw, err := process.Output(ctx, l.Root, req.Prompt, "claude", args...)
		if err != nil {
			return nil, err
		}
		var envelope struct {
			Result string
			Usage  *Usage
			Failed bool `json:"is_error"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, err
		}
		record(ctx, envelope.Usage)
		if envelope.Failed {
			return nil, errors.New("claude generation failed")
		}
		return json.RawMessage(envelope.Result), nil
	}
	tmp, err := process.TempDir()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	schema, out := filepath.Join(tmp, "schema.json"), filepath.Join(tmp, "response.json")
	if err := os.WriteFile(schema, req.Schema, 0600); err != nil {
		return nil, err
	}
	args := []string{"exec", "-s", "read-only", "-c", `approval_policy="never"`, "--ephemeral",
		"--skip-git-repo-check", "--output-schema", schema, "-o", out, "-C", l.Root}
	if l.Model != "" {
		args = append(args, "-m", l.Model)
	}
	args = append(args, "--json", "-c", fmt.Sprintf("model_reasoning_effort=%q", l.Reasoning), "-")
	events, err := process.Output(ctx, l.Root, req.Prompt, "codex", args...)
	if err != nil {
		return nil, err
	}
	for line := range bytes.Lines(events) {
		var event struct {
			Type  string
			Usage *Usage
		}
		if json.Unmarshal(line, &event) == nil && event.Type == "turn.completed" {
			record(ctx, event.Usage)
		}
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	if !json.Valid(data) {
		return nil, errors.New("codex output is not strict JSON")
	}
	return data, nil
}
