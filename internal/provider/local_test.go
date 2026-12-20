//go:build unix

package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"siever/internal/mutant"
)

func TestCLIAdapters(t *testing.T) {
	for _, tc := range []struct{ name, effort string }{
		{"codex", ""}, {"codex", "xhigh"}, {"claude", ""},
	} {
		t.Run(tc.name+tc.effort, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.Join(dir, "repo with spaces")
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			script := `#!/bin/sh
set -eu
printf '%s\n' "$@" > args
cat > prompt
while [ "$#" -gt 0 ]; do
  case "$1" in
    --output-schema) cp "$2" schema ;;
    -o) printf '{"mutants":[]}' > "$2" ;;
  esac
  shift
done
case "$0" in
  *claude) echo '{"result":"{\"mutants\":[]}","usage":{"input_tokens":30,"output_tokens":5}}' ;;
  *) echo "diagnostics only"
     echo '{"type":"turn.completed","usage":{"input_tokens":30,"output_tokens":5}}' ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, tc.name), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			p, err := New(Config{Name: tc.name, Root: root, Model: "model-name", Reasoning: tc.effort})
			if err != nil {
				t.Fatal(err)
			}
			ctx, usage := Track(t.Context())
			raw, err := p.Complete(ctx, Request{"mutants", "multi\nline", mutant.Schema})
			if err != nil || !json.Valid(raw) {
				t.Fatalf("%v %s", err, raw)
			}
			if u := usage(); u == nil || *u != (Usage{30, 5}) {
				t.Fatal(u)
			}
			read := func(name string) string {
				b, err := os.ReadFile(filepath.Join(root, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			if read("prompt") != "multi\nline" {
				t.Error("stdin changed")
			}
			args := strings.Split(strings.TrimSuffix(read("args"), "\n"), "\n")
			if tc.name == "claude" {
				if !slices.Contains(args, "-p") || !slices.Contains(args, "--model") || !slices.Contains(args, "model-name") {
					t.Fatal(args)
				}
				return
			}
			effort := tc.effort
			if effort == "" {
				effort = "medium"
			}
			if len(args) != 19 {
				t.Fatal(args)
			}
			want := []string{"exec", "-s", "read-only", "-c", `approval_policy="never"`, "--ephemeral", "--skip-git-repo-check", "--output-schema", args[8], "-o", args[10], "-C", root, "-m", "model-name", "--json", "-c", `model_reasoning_effort="` + effort + `"`, "-"}
			if !slices.Equal(args, want) || read("schema") != string(mutant.Schema) {
				t.Fatalf("args %q want %q", args, want)
			}
			for _, path := range []string{args[8], args[10]} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("leaked %s", path)
				}
			}
		})
	}
}
