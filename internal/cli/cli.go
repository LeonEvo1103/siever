// Package cli routes subcommands and owns flag parsing and output destinations.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"siever/internal/gitutil"
	"siever/internal/provider"
	"siever/internal/report"
	"siever/internal/runner"
)

const Version = "v0.2.0"

const usage = `siever — semantic mutation testing

Usage: siever <command> [flags]

  challenge   Test semantic mutations in a committed snapshot
  diff        Restrict mutations to changed lines in base...head
  doctor      Inspect Git, test runner and provider availability
  version     Print version

Run siever <command> --help for command flags.
`

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	name := args[0]
	switch name {
	case "--help", "-h", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "--version", "version":
		if len(args) > 1 {
			fmt.Fprintln(stderr, "version takes no arguments")
			return 2
		}
		fmt.Fprintln(stdout, "siever", Version)
		return 0
	case "challenge", "diff", "doctor":
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", name, usage)
		return 2
	}
	flags := flag.NewFlagSet("siever "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("repo", ".", "Git repository directory")
	var opts options
	if name != "doctor" {
		opts.bind(flags, name == "diff")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		return 2
	}
	if name == "doctor" {
		return doctor(ctx, *dir, stdout)
	}
	if err := opts.validate(); err != nil {
		fmt.Fprintln(stderr, "siever:", err)
		return 2
	}
	if err := opts.run(ctx, *dir, stdout); err != nil {
		fmt.Fprintln(stderr, "siever:", err)
		if ctx.Err() != nil {
			return 130
		}
		return 1
	}
	return 0
}

type options struct {
	runner.Config
	files, base, head, format, out string
	diff                           bool
}

func (o *options) bind(f *flag.FlagSet, diff bool) {
	o.diff = diff
	o.head = "HEAD"
	if diff {
		f.StringVar(&o.base, "base", "main", "Base revision for the three-dot diff")
		f.StringVar(&o.head, "head", "HEAD", "Head revision to check out and test")
	}
	f.StringVar(&o.files, "files", "", "Comma-separated tracked files relative to repo root")
	f.StringVar(&o.Selection.Target, "target", "", "Limit to this repo-relative directory")
	f.StringVar(&o.TestCmd, "test-cmd", "", "Test command (default auto-detect)")
	f.StringVar(&o.BuildCmd, "build-cmd", "", "Compile precheck (default go test -run=^$ ./... in Go modules)")
	f.IntVar(&o.Count, "count", 8, "Number of mutations to request")
	f.IntVar(&o.Concurrency, "concurrency", 2, "Maximum concurrent mutation worktrees")
	f.DurationVar(&o.Timeout, "timeout", 0, "Command timeout, e.g. 45s (auto max(30s, 5×baseline))")
	f.StringVar(&o.ProviderName, "provider", "", "codex, claude, openai, anthropic, deepseek, openrouter, ollama or mock (default auto)")
	f.StringVar(&o.Model, "model", "", "Provider model override")
	f.StringVar(&o.Reasoning, "reasoning", "", "Reasoning effort for Codex or OpenAI: low, medium, high, xhigh")
	f.BoolVar(&o.Prove, "prove", false, "Verify surviving mutations with generated Go regression tests")
	f.IntVar(&o.ProveRuns, "prove-runs", 3, "Number of Green and Red verification runs per --prove test patch")
	f.StringVar(&o.Deps, "deps", "none", "Worktree dependencies: none or link")
	f.StringVar(&o.Lang, "lang", "en", "Report and prompt language: en or zh")
	f.BoolVar(&o.NoFilter, "no-filter", false, "Skip skeptic review of survivors")
	f.StringVar(&o.format, "format", "term", "Report format: term, json or markdown")
	f.StringVar(&o.out, "out", "", "Write report to file instead of stdout")
	f.IntVar(&o.Selection.MaxFiles, "max-files", 6, "Maximum files sent per prompt")
}

func (o *options) validate() error {
	if o.ProveRuns <= 0 {
		return fmt.Errorf("invalid --prove-runs %d (must be >= 1)", o.ProveRuns)
	}
	if o.Lang != "en" && o.Lang != "zh" {
		return fmt.Errorf("invalid --lang %q", o.Lang)
	}
	if o.Deps != "none" && o.Deps != "link" {
		return fmt.Errorf("invalid --deps %q", o.Deps)
	}
	if !slices.Contains([]string{"term", "json", "markdown"}, o.format) {
		return fmt.Errorf("invalid --format %q", o.format)
	}
	if !slices.Contains([]string{"", "low", "medium", "high", "xhigh"}, o.Reasoning) {
		return fmt.Errorf("invalid --reasoning %q", o.Reasoning)
	}
	if o.diff && (o.base == "" || o.head == "") {
		return errors.New("--base and --head cannot be empty")
	}
	if o.files != "" {
		for _, s := range strings.Split(o.files, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				return errors.New("empty path in --files")
			}
			o.Selection.Files = append(o.Selection.Files, s)
		}
	}
	return nil
}

func (o *options) run(ctx context.Context, dir string, stdout io.Writer) error {
	repo, err := gitutil.Open(ctx, dir, o.base, o.head)
	if err != nil {
		return err
	}
	o.Repo = repo
	if o.ProviderName == "" {
		o.ProviderName = provider.Auto()
	}
	o.Provider, err = provider.New(provider.Config{Name: o.ProviderName, Model: o.Model, Reasoning: o.Reasoning, Root: repo.Root})
	if err != nil {
		return err
	}
	if o.out != "" {
		o.OnProgress = func(rep runner.Report) {
			_ = writeFile(o.out, o.format, rep)
		}
	}
	rep, err := runner.Run(ctx, o.Config)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.out == "" {
		return report.Write(stdout, o.format, rep, terminal(stdout))
	}
	return writeFile(o.out, o.format, rep)
}

func terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Write beside the destination and rename only after successful rendering.
func writeFile(path, format string, r runner.Report) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".siever-report-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	renderErr := report.Write(f, format, r, false)
	if err := errors.Join(renderErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
