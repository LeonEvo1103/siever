package provider

import (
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
		args := []string{"-p", "--output-format", "text", "--tools", "", "--no-session-persistence"}
		if l.Model != "" {
			args = append(args, "--model", l.Model)
		}
		return process.Output(ctx, l.Root, req.Prompt, "claude", args...)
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
	effort := l.Reasoning
	if effort == "" {
		effort = "medium"
	}
	args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", effort), "-")
	if _, err := process.Output(ctx, l.Root, req.Prompt, "codex", args...); err != nil {
		return nil, err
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
