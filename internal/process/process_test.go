package process

import (
	"strings"
	"testing"
)

func TestDiagnosticTail(t *testing.T) {
	var log Tail
	for _, n := range []int{5000, 3000, 2500, 1} {
		b := []byte(strings.Repeat("x", n))
		if wrote, err := log.Write(b); wrote != n || err != nil {
			t.Fatal(wrote, err)
		}
	}
	log.Write([]byte("done"))
	if len(log.String()) != 4096 || !strings.HasSuffix(log.String(), "done") {
		t.Fatal("missing diagnostic tail")
	}
}

func TestDropGitOverrides(t *testing.T) {
	t.Setenv("GIT_DIR", "/wrong")
	t.Setenv("GIT_INDEX_FILE", "/wrong")
	for _, kv := range Command(t.Context(), t.TempDir(), "git", "--version").Env {
		if strings.HasPrefix(kv, "GIT_DIR=") || strings.HasPrefix(kv, "GIT_INDEX_FILE=") {
			t.Fatal("inherited parent Git environment")
		}
	}
}
