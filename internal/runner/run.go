package runner

import (
	"context"
	"errors"
	"fmt"
	"time"

	"siever/internal/filter"
	"siever/internal/gitutil"
	"siever/internal/mutant"
	"siever/internal/provider"
)

type Config struct {
	Repo               gitutil.Repo
	Selection          mutant.Selection
	TestCmd, BuildCmd  string
	Count, Concurrency int
	Timeout            time.Duration
	Provider           provider.Provider
	ProviderName       string
	NoFilter           bool
}

func Run(ctx context.Context, c Config) (Report, error) {
	if c.Count <= 0 || c.Concurrency <= 0 || c.Selection.MaxFiles <= 0 || c.Timeout < 0 {
		return Report{}, errors.New("count, concurrency and max-files must be positive; timeout cannot be negative")
	}
	rep := Report{Head: c.Repo.Head, Base: c.Repo.Base, Requested: c.Count, Provider: c.ProviderName, Filtered: !c.NoFilter}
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
		elapsed, err := baseline(ctx, dir, c.TestCmd, c.Timeout)
		if err != nil {
			return err
		}
		if c.Timeout == 0 {
			c.Timeout = max(30*time.Second, 5*elapsed)
		}
		rep.TestCmd, rep.BuildCmd = c.TestCmd, c.BuildCmd
		rep.BaselineMS, rep.TimeoutMS = elapsed.Milliseconds(), c.Timeout.Milliseconds()
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	selected := make(map[string]mutant.Source, len(sources))
	for _, s := range sources {
		rep.Files = append(rep.Files, s.Path)
		selected[s.Path] = s
	}
	var batch struct {
		Mutants []mutant.Mutant `json:"mutants"`
	}
	req := provider.Request{Name: "mutants", Prompt: mutant.Prompt(sources, c.Count), Schema: mutant.Schema}
	if err := provider.Ask(ctx, c.Provider, req, &batch); err != nil {
		return Report{}, fmt.Errorf("generate mutants: %w", err)
	}
	if len(batch.Mutants) == 0 {
		return Report{}, errors.New("provider generated no mutants")
	}
	items := batch.Mutants[:min(c.Count, len(batch.Mutants))]
	rep.Results, err = c.execute(ctx, items, selected)
	if err != nil {
		return Report{}, err
	}
	if !c.NoFilter {
		if err := review(ctx, c.Provider, sources, rep.Results); err != nil {
			return Report{}, fmt.Errorf("skeptic filter: %w", err)
		}
	}
	rep.Summary = Summarize(rep.Results)
	return rep, nil
}

func review(ctx context.Context, p provider.Provider, sources []mutant.Source, results []Result) error {
	var survivors []filter.Survivor
	for _, r := range results {
		if r.Outcome == Survived {
			survivors = append(survivors, filter.Survivor{ID: r.ID, Diff: r.Diff})
		}
	}
	reviews, err := filter.Evaluate(ctx, p, sources, survivors)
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
