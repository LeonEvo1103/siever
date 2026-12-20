package cli

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"siever/internal/process"
	"siever/internal/provider"
	"siever/internal/runner"
)

func doctor(ctx context.Context, dir string, w io.Writer) int {
	status := 0
	version, err := process.Output(ctx, dir, "", "git", "--version")
	if err != nil {
		fmt.Fprintln(w, "git unavailable:", err)
		status = 1
	} else {
		fmt.Fprintln(w, strings.TrimSpace(string(version)))
		if root, err := process.Output(ctx, dir, "", "git", "rev-parse", "--show-toplevel"); err == nil {
			dir = strings.TrimSpace(string(root))
		}
	}
	cmd := runner.DetectTest(dir)
	switch {
	case cmd == "":
		fmt.Fprintln(w, "Test runner undetected (use --test-cmd)")
	default:
		name := strings.Fields(cmd)[0]
		if _, err := exec.LookPath(name); err != nil {
			fmt.Fprintf(w, "Test runner missing: %s\n", name)
			status = 1
		} else {
			fmt.Fprintf(w, "Test runner: %s\n", cmd)
		}
	}
	fmt.Fprintln(w, "Providers (configuration only)")
	for _, p := range provider.Detect() {
		state := "missing"
		if p.Available {
			state = "detected"
		}
		fmt.Fprintf(w, "  %-12s %-9s %s\n", p.Name, state, p.Source)
	}
	fmt.Fprintln(w, "  mock         built-in  offline")
	if pick := provider.Auto(); pick != "" {
		fmt.Fprintln(w, "Auto provider:", pick)
	} else {
		fmt.Fprintln(w, "No auto provider detected")
	}
	return status
}
