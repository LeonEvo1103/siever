package runner

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"siever/internal/filter"
	"siever/internal/gitutil"
	"siever/internal/mutant"
	"siever/internal/provider"
)

type Config struct {
	Repo                          gitutil.Repo
	Selection                     mutant.Selection
	TestCmd, BuildCmd             string
	Count, Concurrency, ProveRuns int
	Timeout                       time.Duration
	Provider                      provider.Provider
	ProviderName                  string
	NoFilter, Prove               bool
	Model, Reasoning, Lang, Deps  string
	OnProgress                    func(Report)
	base                          baselineInfo
}

func Run(ctx context.Context, c Config) (Report, error) {
	if c.Count <= 0 || c.Concurrency <= 0 || c.Selection.MaxFiles <= 0 || c.Timeout < 0 {
		return Report{}, errors.New("count, concurrency and max-files must be positive; timeout cannot be negative")
	}
	start := time.Now()
	ctx, usage := provider.Track(ctx)
	if c.Lang == "" {
		c.Lang = "en"
	}
	if c.Lang != "en" && c.Lang != "zh" {
		return Report{}, errors.New("invalid --lang (expected en or zh)")
	}
	if c.Deps != "" && c.Deps != "none" && c.Deps != "link" {
		return Report{}, errors.New("invalid --deps (expected none or link)")
	}
	c.Repo.LinkDeps = c.Deps == "link"
	settings := provider.Config{Name: c.ProviderName, Model: c.Model, Reasoning: c.Reasoning}.Defaults()
	in := mutant.Input{Count: c.Count, Lang: c.Lang}
	rep := Report{
		Head: c.Repo.Head, Base: c.Repo.Base, Requested: c.Count, Filtered: !c.NoFilter,
		Provider: c.ProviderName, Model: settings.Model, Reasoning: settings.Reasoning, Lang: c.Lang,
	}
	var sources []mutant.Source
	err := c.Repo.WithTree(ctx, func(dir string) error {
		var err error
		c.TestCmd, c.BuildCmd, err = commands(dir, c.TestCmd, c.BuildCmd)
		if err != nil {
			return err
		}
		// Capture inputs before the baseline can generate files or edit sources.
		sources, err = mutant.Select(ctx, c.Repo, dir, c.Selection)
		if err != nil {
			return err
		}
		in.Tests, err = mutant.Companions(ctx, dir, sources)
		if err != nil {
			return err
		}
		c.base, err = baseline(ctx, dir, c.TestCmd, c.Timeout)
		rep.BaselineTestsRun = c.base.tests
		elapsed := c.base.duration
		if err != nil {
			return err
		}
		if rep.BaselineTestsRun == nil {
			msg := "Unknown test runner. Cannot verify baseline test count."
			if c.Lang == "zh" {
				msg = "未识别测试命令，无法确认基线执行的测试数量。"
			}
			rep.Warnings = append(rep.Warnings, msg)
		}
		if c.Timeout == 0 {
			c.Timeout = max(30*time.Second, 5*elapsed)
		}
		rep.TestCmd, rep.BuildCmd = c.TestCmd, c.BuildCmd
		rep.BaselineMS, rep.TimeoutMS = elapsed.Milliseconds(), c.Timeout.Milliseconds()
		return nil
	})
	if err != nil {
		return rep, err
	}
	in.Sources = mutant.Excerpts(sources)
	selected := make(map[string]mutant.Source, len(sources))
	for _, s := range sources {
		rep.Files = append(rep.Files, s.Path)
		selected[s.Path] = s
	}
	var batch struct {
		Mutants []mutant.Mutant `json:"mutants"`
	}
	req := provider.Request{Name: "mutants", Prompt: in.Prompt(), Schema: mutant.Schema}
	if err := provider.Ask(ctx, c.Provider, req, &batch); err != nil {
		return Report{}, fmt.Errorf("generate mutants: %w", err)
	}
	if len(batch.Mutants) == 0 {
		return Report{}, errors.New("provider generated no mutants")
	}
	items := batch.Mutants[:min(c.Count, len(batch.Mutants))]
	var progressMu sync.Mutex
	snapshot := func(all []Result) Report {
		snap := rep
		completed := make([]Result, 0, len(all))
		for _, r := range all {
			if r.Outcome != "" {
				completed = append(completed, r)
			}
		}
		snap.Results = completed
		snap.Summary = Summarize(completed)
		snap.Usage = usage()
		snap.DurationMS = time.Since(start).Milliseconds()
		return snap
	}
	emit := func(all []Result) {
		if c.OnProgress == nil {
			return
		}
		progressMu.Lock()
		snap := snapshot(all)
		c.OnProgress(snap)
		progressMu.Unlock()
	}
	rep.Results, err = c.execute(ctx, items, selected, emit)
	if err != nil {
		emit(rep.Results)
		return snapshot(rep.Results), err
	}
	emit(rep.Results)
	if !c.NoFilter {
		if err := review(ctx, c.Provider, in, rep.Results); err != nil {
			emit(rep.Results)
			return snapshot(rep.Results), fmt.Errorf("skeptic filter: %w", err)
		}
		emit(rep.Results)
	}
	if c.Prove {
		for i := range rep.Results {
			r := &rep.Results[i]
			if r.Outcome == Survived {
				if err := c.prove(ctx, in, r, selected[r.File]); err != nil {
					emit(rep.Results)
					return snapshot(rep.Results), err
				}
				emit(rep.Results)
			}
		}
	}
	rep.Summary = Summarize(rep.Results)
	rep.Usage = usage()
	rep.DurationMS = time.Since(start).Milliseconds()
	emit(rep.Results)
	return rep, nil
}

func review(ctx context.Context, p provider.Provider, in mutant.Input, results []Result) error {
	var survivors []filter.Survivor
	for _, r := range results {
		if r.Outcome == Survived {
			survivors = append(survivors, filter.Survivor{ID: r.ID, Diff: r.Diff})
		}
	}
	reviews, err := filter.Evaluate(ctx, p, in, survivors)
	if err != nil {
		return err
	}
	for i := range results {
		if review, ok := reviews[results[i].ID]; ok {
			results[i].Review = &review
			if review.Equivalent {
				results[i].Outcome = Equivalent
			}
		}
	}
	return nil
}
