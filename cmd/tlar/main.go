package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/pgalka0/tlar/internal/analyze"
	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/config"
	"github.com/pgalka0/tlar/internal/gitx"
)

const usage = `TLAR — Tinder Like Agent Reviewer

Usage:
  tlar [flags]            review the current branch (or --pr) card by card
  tlar analyze [flags]    build the deck and print it as JSON (no UI)
  tlar init               write a starter .tlar.yaml in the repository root
  tlar version            print the version

Flags:
  --pr N         review pull request N instead of the current branch
  --scope NAME   scope from .tlar.yaml (default: default_scope)
  --no-cache     ignore the cached deck and analyse again
  -C DIR         run as if started in DIR
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tlar:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "review"
	if len(args) > 0 {
		switch args[0] {
		case "analyze", "init", "review":
			cmd, args = args[0], args[1:]
		case "version", "--version", "-v":
			fmt.Println("tlar", version())
			return nil
		case "help", "--help", "-h":
			fmt.Print(usage)
			return nil
		}
	}
	fs := flag.NewFlagSet("tlar", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	pr := fs.String("pr", "", "")
	scope := fs.String("scope", "", "")
	noCache := fs.Bool("no-cache", false, "")
	dir := fs.String("C", ".", "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	root, err := gitx.Root(*dir)
	if err != nil {
		return errors.New("not inside a git repository")
	}
	if cmd == "init" {
		return initConfig(root)
	}

	cfg, err := config.Load(root)
	if err != nil {
		return err
	}
	scopeName, sc, err := cfg.ResolveScope(*scope)
	if err != nil {
		return err
	}
	target, err := gitx.ResolveTarget(root, *pr, cfg.Base)
	if err != nil {
		return err
	}

	if target.CheckedOut {
		if dirty, _ := gitx.Run(root, "status", "--porcelain", "--untracked-files=no"); dirty != "" {
			fmt.Fprintln(os.Stderr, "tlar: warning: uncommitted changes are not part of the review (only commits are), but Claude may read them from disk")
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	deck, err := buildDeck(ctx, analyze.Options{
		RepoRoot: root, Config: cfg, Target: target, ScopeName: scopeName, Scope: sc, NoCache: *noCache,
	})
	if err != nil {
		return err
	}

	switch cmd {
	case "analyze":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(deck)
	default:
		return review(root, cfg, target, deck)
	}
}

func buildDeck(ctx context.Context, o analyze.Options) (*cards.Deck, error) {
	what := o.Target.Branch
	if o.Target.PR > 0 {
		what = fmt.Sprintf("PR #%d (%s)", o.Target.PR, o.Target.Branch)
	}
	fmt.Fprintf(os.Stderr, "tlar: analysing %s, scope %s\n", what, o.ScopeName)

	start := time.Now()
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	status := make(chan string, 64)
	done := make(chan struct{})
	go func() {
		last, i := "starting claude", 0
		tick := time.NewTicker(120 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case s := <-status:
				last = s
			case <-tick.C:
				i++
			case <-done:
				fmt.Fprint(os.Stderr, "\r\033[K")
				return
			}
			line := fmt.Sprintf("%s %3ds  %s", frames[i%len(frames)], int(time.Since(start).Seconds()), last)
			if len(line) > 110 {
				line = line[:110]
			}
			fmt.Fprintf(os.Stderr, "\r\033[K%s", line)
		}
	}()
	o.Progress = func(s string) {
		select {
		case status <- s:
		default:
		}
	}
	deck, err := analyze.Run(ctx, o)
	close(done)
	time.Sleep(20 * time.Millisecond)
	if err != nil {
		return nil, err
	}
	covered, total := deck.Coverage(nil)
	fmt.Fprintf(os.Stderr, "tlar: %d cards, %d%% of %d changed lines covered", len(deck.Cards), pct(covered, total), total)
	if deck.Meta.CostUSD > 0 {
		fmt.Fprintf(os.Stderr, " (%.0fs, $%.2f)", deck.Meta.DurationSec, deck.Meta.CostUSD)
	}
	fmt.Fprintln(os.Stderr)
	return deck, nil
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		rev, dirty := "", false
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				dirty = s.Value == "true"
			}
		}
		if rev != "" {
			if len(rev) > 7 {
				rev = rev[:7]
			}
			if dirty {
				rev += "-dirty"
			}
			return rev
		}
		if info.Main.Version != "" {
			return info.Main.Version
		}
	}
	return "dev"
}

func pct(a, b int) int {
	if b == 0 {
		return 0
	}
	return a * 100 / b
}

func initConfig(root string) error {
	path := filepath.Join(root, config.FileName)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	if err := os.WriteFile(path, []byte(config.Template), 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", path)
	return nil
}
