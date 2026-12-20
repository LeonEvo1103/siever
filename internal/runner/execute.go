package runner

import (
	"context"
	"sync"
	"time"

	"siever/internal/gitutil"
	"siever/internal/mutant"
)

// Workers own disjoint result slots. Wait for every cleanup before returning,
// even if a sibling failed or the caller received an interrupt.
func (c Config) execute(ctx context.Context, items []mutant.Mutant, sources map[string]mutant.Source) ([]Result, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	results := make([]Result, len(items))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(c.Concurrency, len(items)) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				r := &results[i]
				r.ID, r.Mutant = i+1, items[i]
				start := time.Now()
				if err := c.one(ctx, r, sources); err != nil {
					cancel(err)
					return
				}
				if r.Outcome == ApplyError {
					r.Diff = r.ProposedDiff()
				}
				r.DurationMS = time.Since(start).Milliseconds()
			}
		})
	}
send:
	for i := range items {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	return results, context.Cause(ctx)
}

func (c Config) one(ctx context.Context, r *Result, sources map[string]mutant.Source) error {
	src, ok := sources[r.File]
	if !ok {
		r.Outcome, r.Detail = ApplyError, "file outside selected sources"
		return nil
	}
	replacement, line, err := src.Replace(r.Mutant)
	if err != nil {
		r.Outcome, r.Detail = ApplyError, err.Error()
		return nil
	}
	r.Line = line
	return c.Repo.WithTree(ctx, func(dir string) error {
		if err := src.Write(dir, replacement); err != nil {
			r.Outcome, r.Detail = ApplyError, err.Error()
			return nil
		}
		// Capture only the edit, before the build or tests touch the checkout.
		diff, err := gitutil.Diff(ctx, dir, src.Path)
		if err != nil {
			return err
		}
		r.Diff = diff
		if c.BuildCmd != "" {
			failed, _, detail, err := runStep(ctx, dir, c.BuildCmd, c.Timeout)
			if err != nil {
				return err
			}
			if failed {
				r.Outcome, r.Detail = CompileError, detail
				return nil
			}
		}
		failed, timedOut, detail, err := runStep(ctx, dir, c.TestCmd, c.Timeout)
		if err != nil {
			return err
		}
		r.Detail = detail
		switch {
		case timedOut:
			r.Outcome = Timeout
		case failed:
			r.Outcome = Killed
		default:
			r.Outcome = Survived
		}
		return nil
	})
}
