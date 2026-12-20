package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"siever/internal/process"
)

func exists(dir, name string) bool {
	info, err := os.Stat(filepath.Join(dir, name))
	return err == nil && info.Mode().IsRegular()
}

func DetectTest(dir string) string {
	for _, x := range []struct{ file, cmd string }{
		{"go.mod", "go test ./..."}, {"pytest.ini", "pytest"}, {"pyproject.toml", "pytest"},
		{"setup.py", "pytest"}, {"requirements.txt", "pytest"}, {"Cargo.toml", "cargo test"}, {"package.json", "npm test"},
	} {
		if exists(dir, x.file) {
			return x.cmd
		}
	}
	for _, pattern := range []string{"test_*.py", "*_test.py", "tests/*.py"} {
		if files, _ := filepath.Glob(filepath.Join(dir, pattern)); len(files) > 0 {
			return "pytest"
		}
	}
	return ""
}

func commands(dir, test, build string) (string, string, error) {
	if strings.TrimSpace(test) == "" {
		test = DetectTest(dir)
	}
	if test == "" {
		return "", "", errors.New("cannot detect test runner; supply --test-cmd")
	}
	if strings.TrimSpace(build) == "" {
		if g := parseGo(test); g != nil {
			build = g.build()
		} else if exists(dir, "go.mod") {
			build = "go test -run=^$ ./..."
		}
	}
	return test, build, nil
}

// runStep distinguishes a non-zero exit from an infrastructure or cancellation error.
func runStep(ctx context.Context, dir, cmd string, limit time.Duration) (failed, timedOut bool, detail string, err error) {
	step, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := process.Shell(step, dir, cmd)
	if ctx.Err() != nil {
		return false, false, "", ctx.Err()
	}
	if err == nil {
		return false, false, "", nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true, true, fmt.Sprintf("exceeded %s", limit), nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false, false, "", err
	}
	return true, false, strings.TrimSpace(exit.Error() + "\n" + out), nil
}
