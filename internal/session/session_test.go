package session

import (
	"reflect"
	"testing"

	"github.com/pgalka0/tlar/internal/cards"
)

func TestBuckets(t *testing.T) {
	card := func(m cards.Mode, v cards.Verdict) cards.Card { return cards.Card{Mode: m, Verdict: v} }
	cases := []struct {
		name string
		c    cards.Card
		d    Decision
		want []Bucket
	}{
		{"dislike a deviation", card(cards.ModeRule, cards.VerdictDeviates), Dislike, []Bucket{Fix}},
		{"dislike conforming code: rule is wrong", card(cards.ModeRule, cards.VerdictConforms), Dislike, []Bucket{RuleChange}},
		{"star a deviation: rule is wrong", card(cards.ModeRule, cards.VerdictDeviates), Star, []Bucket{RuleChange}},
		{"like conforming code", card(cards.ModeRule, cards.VerdictConforms), Like, []Bucket{Approved}},
		{"dislike new ground", card(cards.ModeNewGround, cards.VerdictUnclear), Dislike, []Bucket{Fix, MissingRule}},
		{"like new ground", card(cards.ModeNewGround, cards.VerdictUnclear), Like, []Bucket{MissingRule}},
		{"dislike contradiction", card(cards.ModeContradiction, cards.VerdictUnclear), Dislike, []Bucket{Fix, Contradiction}},
	}
	for _, c := range cases {
		if got := Buckets(c.c, c.d); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSavePathTemplate(t *testing.T) {
	dir := t.TempDir()
	s := New(&cards.Deck{Meta: cards.Meta{PR: 7, Branch: "feat/x", HeadSHA: "abcdef123456", Scope: "backend"}}, "Jan Kowalski")
	rel, err := s.Save(dir, "docs/tlar/pr-{pr}/{sha}-{reviewer}-{scope}.md", "en")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "docs/tlar/pr-7/abcdef1-jan-kowalski-backend.md" {
		t.Fatal(rel)
	}
	if _, err := s.Save(dir, "../outside.md", "en"); err == nil {
		t.Fatal("expected an error for a path outside the repo")
	}
}
