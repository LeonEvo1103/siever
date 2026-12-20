package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"siever/internal/process"
)

type baselineInfo struct {
	duration time.Duration
	tests    *int
	goCmd    *goCommand
	coverage *coverage
}

func baseline(ctx context.Context, dir, cmd string, limit time.Duration) (baselineInfo, error) {
	if limit == 0 {
		limit = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	info := baselineInfo{goCmd: parseGo(cmd)}
	count := counter{kind: detectSuite(cmd)}
	profile := ""
	if info.goCmd != nil {
		tmp, err := process.TempDir()
		if err != nil {
			return info, err
		}
		defer os.RemoveAll(tmp)
		profile = filepath.Join(tmp, "cover.out")
		cmd = info.goCmd.test(profile)
	}
	start := time.Now()
	log, err := process.Observe(ctx, dir, cmd, count.observe)
	info.duration = time.Since(start)
	if count.kind != "" {
		info.tests = &count.n
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return info, fmt.Errorf("baseline timed out after %s: %w", limit, err)
	}
	var exit *exec.ExitError
	noTests := errors.As(err, &exit) && ((count.kind == pytestSuite && exit.ExitCode() == 5) || (count.kind == jestSuite && count.n == 0 && count.empty))
	if noTests || (err == nil && info.tests != nil && count.n == 0) {
		return info, fmt.Errorf("BASELINE_ZERO_TESTS: no tests passed (%s); check test selection and skipped tests\n%s", count.kind, log)
	}
	if err != nil {
		return info, fmt.Errorf("baseline failed (%s): %w\n%s", cmd, err, log)
	}
	if info.goCmd != nil {
		info.coverage, err = loadCoverage(ctx, dir, info.goCmd, profile)
		if err != nil {
			return info, fmt.Errorf("baseline coverage: %w", err)
		}
	}
	return info, nil
}
