package main

import (
	"fmt"
	"os"

	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/config"
	"github.com/pgalka0/tlar/internal/gitx"
	"github.com/pgalka0/tlar/internal/session"
	"github.com/pgalka0/tlar/internal/tui"
)

func review(root string, cfg *config.Config, t *gitx.Target, deck *cards.Deck) error {
	head, _ := gitx.HeadSHA(root)
	s := session.New(deck, gitx.UserName(root))
	save, err := tui.Run(tui.Options{Session: s, RepoRoot: root, Tags: cfg.Tags, OnDisk: head == t.HeadSHA})
	if err != nil {
		return err
	}
	if !save {
		fmt.Fprintln(os.Stderr, "tlar: quit without saving a report")
		return nil
	}
	rel, err := s.Save(root, cfg.Reports.Path, cfg.Language)
	if err != nil {
		return err
	}
	fmt.Println("tlar: report written to", rel)
	fmt.Printf("tlar: hand it to the coding agent, e.g.:\n  claude \"Apply the fixes from %s (section 1)\"\n", rel)

	switch {
	case !*cfg.Reports.Commit:
		return nil
	case !t.CheckedOut:
		fmt.Fprintln(os.Stderr, "tlar: report not committed: the reviewed branch is not checked out here")
		return nil
	}
	msg := fmt.Sprintf("tlar: review %s @ %s (%s)", what(t), short(t.HeadSHA), deck.Meta.Scope)
	sha, err := gitx.CommitFile(root, rel, msg)
	if err != nil {
		return fmt.Errorf("report written but not committed: %w", err)
	}
	fmt.Printf("tlar: committed %s (not pushed)\n", sha)
	return nil
}

func what(t *gitx.Target) string {
	if t.PR > 0 {
		return fmt.Sprintf("PR #%d", t.PR)
	}
	return t.Branch
}

func short(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
