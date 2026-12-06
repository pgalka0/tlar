package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/session"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TLAR_DECK=<deck.json> TLAR_REPO=<repo> go test ./internal/tui -run Smoke -v
func TestSmoke(t *testing.T) {
	path, repo := os.Getenv("TLAR_DECK"), os.Getenv("TLAR_REPO")
	if path == "" {
		t.Skip("TLAR_DECK not set")
	}
	raw, _ := os.ReadFile(path)
	var d cards.Deck
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	s := session.New(&d, "Test User")
	var m tea.Model = New(Options{Session: s, RepoRoot: repo, Tags: []string{"wrong layer", "naming"}})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 45})
	show := func(label string) {
		out := ansi.ReplaceAllString(m.(Model).View().Content, "")
		if os.Getenv("TLAR_SHOW") == label {
			fmt.Println(out)
		}
	}
	key := func(k string) {
		var msg tea.KeyPressMsg
		switch k {
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		default:
			msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		m, _ = m.Update(msg)
	}
	show("map")
	key("enter")
	show("card1")
	key("up")
	show("card1x")
	key("up")
	key("left")
	key("1")
	key("2")
	show("tags")
	key("enter")
	for _, r := range "keep the stamp out of the engine" {
		key(string(r))
	}
	show("note")
	key("enter")
	key("right")
	key("s")
	key("down")
	key("q")
	show("summary")
	key("w")
	if !m.(Model).Save {
		t.Fatal("expected save")
	}
	rep := s.Render("pl")
	if os.Getenv("TLAR_SHOW") == "report" {
		fmt.Println(rep)
	}
	if !strings.Contains(rep, "keep the stamp out of the engine") {
		t.Fatal("note missing from report")
	}
}
