//go:build unix

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"siever/internal/mutant"
)

func TestSignalCleanup(t *testing.T) {
	// Re-enter the production main in a child, including its signal handling.
	if os.Getenv("SIEVER_TEST_CHILD") == "1" {
		os.Args = []string{"siever", "challenge", "--repo", os.Getenv("TEST_REPO"), "--provider", "mock",
			"--build-cmd", "true", "--test-cmd", `if ! grep -q 'age >= 18' pkg/policy.go; then
				pwd > "$TEST_MARKERS/$(basename "$(dirname "$PWD")")"
				sleep 60
			fi`}
		main()
		return
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := repository(t)
			fixture(t, []mutant.Mutant{patch("age >= 18", "age > 18"), patch("age >= 18", "age < 18")})
			markers := t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSignalCleanup$")
			cmd.Env = append(os.Environ(), "SIEVER_TEST_CHILD=1", "TEST_REPO="+dir, "TEST_MARKERS="+markers)
			var log bytes.Buffer
			cmd.Stdout, cmd.Stderr = &log, &log
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			wait := make(chan error, 1)
			go func() { wait <- cmd.Wait() }()
			for {
				files, err := os.ReadDir(markers)
				if err != nil {
					t.Fatal(err)
				}
				if len(files) == 2 {
					if err := cmd.Process.Signal(sig); err != nil {
						t.Fatal(err)
					}
					if err := <-wait; err == nil || ctx.Err() != nil || cmd.ProcessState.ExitCode() != 130 {
						t.Fatalf("expected graceful cancellation: %v %s", err, log.String())
					}
					for _, f := range files {
						data, err := os.ReadFile(filepath.Join(markers, f.Name()))
						if err != nil || len(data) == 0 {
							t.Fatalf("invalid marker: %s %v", data, err)
						}
						parent := filepath.Dir(strings.TrimSpace(string(data)))
						if _, err := os.Stat(parent); !os.IsNotExist(err) {
							t.Errorf("leaked %s: %v", parent, err)
						}
					}
					break
				}
				select {
				case err := <-wait:
					t.Fatalf("child exited early: %v %s", err, log.String())
				case <-time.After(20 * time.Millisecond):
				}
			}
		})
	}
}
