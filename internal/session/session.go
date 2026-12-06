// Package session holds the reviewer's decisions and turns them into the report.
package session

import (
	"time"

	"github.com/pgalka0/tlar/internal/cards"
)

type Decision string

const (
	None    Decision = ""
	Like    Decision = "like"
	Dislike Decision = "dislike"
	Star    Decision = "star"
	Skip    Decision = "skip"
)

type Answer struct {
	Decision Decision
	Tags     []string
	Note     string
}

type Session struct {
	Deck     *cards.Deck
	Reviewer string
	Started  time.Time
	Answers  map[string]*Answer
}

func New(deck *cards.Deck, reviewer string) *Session {
	return &Session{Deck: deck, Reviewer: reviewer, Started: time.Now(), Answers: map[string]*Answer{}}
}

func (s *Session) Answer(id string) *Answer {
	a, ok := s.Answers[id]
	if !ok {
		a = &Answer{}
		s.Answers[id] = a
	}
	return a
}

func (s *Session) Decision(id string) Decision {
	if a, ok := s.Answers[id]; ok {
		return a.Decision
	}
	return None
}

// Reviewed reports whether the reviewer gave the card a real decision.
func (s *Session) Reviewed(c cards.Card) bool {
	d := s.Decision(c.ID)
	return d == Like || d == Dislike || d == Star
}

// Bucket is where a decision lands in the report; it depends on the card's mode and verdict.
type Bucket int

const (
	Approved Bucket = iota
	Fix
	MissingRule
	RuleChange
	Contradiction
)

// Buckets classifies a reviewed card. A card can land in more than one bucket:
// a dislike on new ground is both a fix for this PR and a rule the docs lack.
func Buckets(c cards.Card, d Decision) []Bucket {
	switch c.Mode {
	case cards.ModeContradiction:
		if d == Dislike {
			return []Bucket{Fix, Contradiction}
		}
		return []Bucket{Contradiction}
	case cards.ModeInferred, cards.ModeNewGround:
		if d == Dislike {
			return []Bucket{Fix, MissingRule}
		}
		return []Bucket{MissingRule}
	default: // rule
		switch {
		case d == Dislike && c.Verdict == cards.VerdictConforms:
			return []Bucket{RuleChange}
		case d == Dislike:
			return []Bucket{Fix}
		case d == Star && c.Verdict == cards.VerdictDeviates:
			return []Bucket{RuleChange}
		}
		return []Bucket{Approved}
	}
}
