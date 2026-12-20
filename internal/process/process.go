// Package process runs child processes without inheriting a parent Git checkout.
package process

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

func Command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	for _, item := range cmd.Environ() {
		key, _, _ := strings.Cut(item, "=")
		switch key {
		case "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE",
			"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX", "GIT_NAMESPACE":
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	cmd.WaitDelay = 2 * time.Second
	configure(cmd)
	return cmd
}

// Tail bounds diagnostic output even for a noisy or stuck test suite.
type Tail struct {
	buf []byte
}

func (t *Tail) Write(p []byte) (int, error) {
	const limit = 4096
	n := len(p)
	if n >= limit {
		t.buf = append(t.buf[:0], p[n-limit:]...)
	} else {
		if extra := len(t.buf) + n - limit; extra > 0 {
			t.buf = t.buf[:copy(t.buf, t.buf[extra:])]
		}
		t.buf = append(t.buf, p...)
	}
	return n, nil
}

func (t *Tail) String() string { return strings.TrimSpace(string(t.buf)) }

// Output keeps machine-readable stdout separate from progress and diagnostics.
func Output(ctx context.Context, dir, input, name string, args ...string) ([]byte, error) {
	return output(ctx, Command(ctx, dir, name, args...), input, name)
}

func ShellOutput(ctx context.Context, dir, script string) ([]byte, error) {
	return output(ctx, shell(ctx, dir, script), "", "shell")
}

func output(ctx context.Context, cmd *exec.Cmd, input, name string) ([]byte, error) {
	cmd.Stdin = strings.NewReader(input)
	var stdout bytes.Buffer
	var stderr Tail
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		if msg := stderr.String(); msg != "" {
			return nil, fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

// Shell runs a user-provided command, including pipelines and environment assignments.
func Shell(ctx context.Context, dir, script string) (string, error) {
	return Observe(ctx, dir, script, nil)
}

// Observe sends complete lines from both streams to visit, including a final
// unterminated line. os/exec serializes writes to the shared writer.
func Observe(ctx context.Context, dir, script string, visit func(string)) (string, error) {
	cmd := shell(ctx, dir, script)
	var output Tail
	var dst io.Writer = &output
	if visit != nil {
		lines := &lineWriter{visit: visit}
		dst = io.MultiWriter(dst, lines)
		defer lines.flush()
	}
	cmd.Stdout, cmd.Stderr = dst, dst
	cmd.Stdin = nil
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return output.String(), err
}

// TempDir creates private staging directories outside the checkout.
func TempDir() (string, error) { return os.MkdirTemp("", "siever-*") }

type lineWriter struct {
	pending strings.Builder
	visit   func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		line, rest, ok := bytes.Cut(p, []byte{'\n'})
		w.pending.Write(line)
		if ok {
			w.flush()
		}
		p = rest
	}
	return n, nil
}

func (w *lineWriter) flush() {
	if w.pending.Len() > 0 {
		w.visit(strings.TrimSuffix(w.pending.String(), "\r"))
		w.pending.Reset()
	}
}
