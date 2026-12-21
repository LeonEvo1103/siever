package runner

import (
	"context"
	"strings"
	"sync"
	"time"

	"siever/internal/gitutil"
	"siever/internal/mutant"
)

// Workers own disjoint result slots. Wait for every cleanup before returning,
// even if a sibling failed or the caller received an interrupt.
func (c Config) execute(ctx context.Context, items []mutant.Mutant, sources map[string]mutant.Source, onDone func([]Result)) ([]Result, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	results := make([]Result, len(items))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var snapMu sync.Mutex
	for range min(c.Concurrency, len(items)) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				var cur Result
				cur.ID, cur.Mutant = i+1, items[i]
				start := time.Now()
				if err := c.one(ctx, &cur, sources); err != nil {
					cancel(err)
					return
				}
				if cur.Diff == "" {
					cur.Diff = cur.ProposedDiff()
				}
				cur.DurationMS = time.Since(start).Milliseconds()
				snapMu.Lock()
				results[i] = cur
				if onDone != nil {
					copied := append([]Result(nil), results...)
					onDone(copied)
				}
				snapMu.Unlock()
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
	replacement, span, err := src.Replace(r.Mutant)
	if err != nil {
		r.Outcome, r.Detail = ApplyError, err.Error()
		return nil
	}
	r.Line, r.EndLine = span.StartLine, span.EndLine
	if err := src.CheckGuards(replacement); err != nil {
		r.Outcome, r.Detail = Rejected, err.Error()
		return nil
	}
	if cov := c.base.coverage; cov != nil && strings.HasSuffix(r.File, ".go") {
		r.Outcome, r.Detail = cov.classify(r.File, span)
	}
	if feature := src.InactiveFeature(span, c.TestCmd+" "+c.BuildCmd); feature != "" {
		r.Outcome, r.Detail = Uncompiled, "inactive Rust feature: "+feature
	}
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
		if r.Outcome != "" {
			return nil
		}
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
