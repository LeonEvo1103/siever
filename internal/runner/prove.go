package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strings"

	"siever/internal/gitutil"
	"siever/internal/mutant"
	"siever/internal/process"
	"siever/internal/proof"
)

type Proof = proof.Proof

func (c Config) prove(ctx context.Context, in mutant.Input, r *Result, src mutant.Source) error {
	if !strings.HasSuffix(r.File, ".go") {
		r.Proof = &Proof{Status: proof.Inconclusive, Detail: "unsupported language for auto-prove"}
		return nil
	}
	if c.base.goCmd == nil {
		r.Proof = &Proof{Status: proof.Inconclusive, Detail: "auto-prove requires a go test command"}
		return nil
	}
	patch, err := proof.Propose(ctx, c.Provider, in, r.ID, r.Diff, r.Review)
	if err != nil {
		r.Proof = &Proof{Status: proof.Inconclusive, Detail: err.Error()}
		return ctx.Err()
	}
	replacement, _, err := src.Replace(r.Mutant)
	if err != nil {
		return err
	}
	var testDiff string
	for _, phase := range []string{"Green", "Red"} {
		err := c.Repo.WithTree(ctx, func(dir string) error {
			if phase == "Red" {
				if err := src.Write(dir, replacement); err != nil {
					return err
				}
			}
			name, err := patch.Apply(dir)
			if err != nil {
				r.Proof = &Proof{Status: proof.Rejected, Detail: err.Error()}
				return nil
			}
			if phase == "Green" {
				// Export only the test before either command can modify the tree.
				if patch.Op == "create" {
					if err := gitutil.IntentToAdd(ctx, dir, patch.File); err != nil {
						r.Proof = &Proof{Status: proof.Rejected, Detail: err.Error()}
						return nil
					}
				}
				testDiff, err = gitutil.Diff(ctx, dir, patch.File)
				if err != nil {
					return err
				}
			}
			events := proofEvents{name: name, dir: path.Dir(patch.File), packages: c.base.coverage.packages}
			r.Proof, err = c.checkTest(ctx, dir, phase, &events)
			return err
		})
		if err != nil || r.Proof != nil {
			return err
		}
	}
	r.Proof = &Proof{Status: proof.Proven, Diff: testDiff, Detail: "new test passed on HEAD and failed on mutant"}
	return nil
}

// A failed check completes the proof with an explanation. Infrastructure
// errors and cancellation stop the run. Only a successful check returns nil,nil.
func (c Config) checkTest(ctx context.Context, dir, phase string, events *proofEvents) (*Proof, error) {
	failed, timeout, detail, err := runStep(ctx, dir, c.BuildCmd, c.Timeout)
	if err != nil {
		return nil, err
	}
	if failed {
		status := proof.Rejected
		if timeout {
			status = proof.Inconclusive
		}
		return &Proof{Status: status, Detail: phase + " compile check: " + detail}, nil
	}
	check, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	log, err := process.Observe(check, dir, c.base.goCmd.test(""), events.observe)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Proof{Status: proof.Inconclusive, Detail: phase + ": " + err.Error()}, nil
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return nil, err
	}
	if !events.valid(phase, err != nil) {
		want := "pass"
		if phase == "Red" {
			want = "fail"
		}
		detail := fmt.Sprintf("%s: expected %s to run and %s\n%s", phase, events.name, want, log)
		return &Proof{Status: proof.Rejected, Detail: detail}, nil
	}
	return nil, nil
}

type proofEvents struct {
	name, dir                        string
	packages                         map[string]string
	ran, passed, failed, buildFailed bool
}

func (e *proofEvents) observe(line string) {
	var ev goEvent
	if json.Unmarshal([]byte(line), &ev) != nil {
		return
	}
	if ev.FailedBuild != "" || ev.Action == "build-fail" {
		e.buildFailed = true
	}
	dir, ok := e.packages[ev.Package]
	if !ok || dir != e.dir || ev.Test != e.name {
		return
	}
	switch ev.Action {
	case "run":
		e.ran = true
	case "pass":
		e.passed = true
	case "fail":
		e.failed = true
	}
}

func (e proofEvents) valid(phase string, failed bool) bool {
	if !e.ran || e.buildFailed {
		return false
	}
	if phase == "Green" {
		return !failed && e.passed && !e.failed
	}
	return failed && e.failed && !e.passed
}
