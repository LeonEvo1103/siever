package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoutingAndFlags(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"version", "extra"}, {"challenge", "--missing"}, {"challenge", "stray"},
		{"challenge", "--lang", "fr"}, {"diff", "--deps", "copy"}, {"challenge", "--format", "html"}, {"challenge", "--files", "a.go,"}, {"challenge", "--reasoning", "max"},
		{"diff", "--base="}, {"diff", "--head="}, {"diff", "--timeout", "foo"}, {"challenge", "--base", "main"}} {
		var out, stderr bytes.Buffer
		if code := Run(t.Context(), args, &out, &stderr); code != 2 || stderr.Len() == 0 {
			t.Errorf("%v exit %d: %s", args, code, stderr.String())
		}
	}
	for _, args := range [][]string{{"version"}, {"--help"}, {"doctor", "--help"}, {"challenge", "--help"}, {"diff", "--help"}} {
		var output bytes.Buffer
		if code := Run(t.Context(), args, &output, &output); code != 0 || !strings.Contains(output.String(), "siever") {
			t.Fatal(args, code, output.String())
		}
	}
}

func TestDoctor(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "fixture-credential")
	var out bytes.Buffer
	if code := Run(t.Context(), []string{"doctor", "--repo", dir}, &out, &out); code != 0 {
		t.Fatal(code, out.String())
	}
	for _, want := range []string{"git version", "go test ./...", "openai", "codex", "claude", "ollama", "anthropic", "deepseek", "openrouter", "mock"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(out.String(), "fixture-credential") {
		t.Error("credential in diagnostic")
	}
}
