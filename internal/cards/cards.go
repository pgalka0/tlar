// Package cards defines the deck: the contract between the analysis (claude -p) and the TUI.
package cards

type Mode string

const (
	ModeRule          Mode = "rule"
	ModeInferred      Mode = "inferred_pattern"
	ModeNewGround     Mode = "new_ground"
	ModeContradiction Mode = "contradiction"
)

type Verdict string

const (
	VerdictConforms Verdict = "conforms"
	VerdictDeviates Verdict = "deviates"
	VerdictUnclear  Verdict = "unclear"
)

type Source struct {
	Path  string `json:"path"`
	Quote string `json:"quote"`

	Verified bool `json:"verified"`
}

// Location points at code in the reviewed commit. Anchor is a short exact substring
// expected within the range; it lets TLAR verify the location deterministically.
type Location struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Anchor    string `json:"anchor"`
	Label     string `json:"label,omitempty"`

	Verified bool   `json:"verified"`
	Problem  string `json:"problem,omitempty"`
	Snippet  string `json:"snippet,omitempty"`
}

type Card struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	Change        string     `json:"change"`
	Title         string     `json:"title"`
	Summary       string     `json:"summary"`
	Mode          Mode       `json:"mode"`
	Verdict       Verdict    `json:"verdict"`
	Assessment    string     `json:"assessment"`
	Sources       []Source   `json:"sources"`
	Heart         *Location  `json:"heart"`
	CallSites     []Location `json:"call_sites"`
	Members       []Location `json:"members"`
	Files         []string   `json:"files"`
	Priority      int        `json:"priority"`
	SuggestedTags []string   `json:"suggested_tags"`

	Warnings []string `json:"warnings,omitempty"`
}

type MapCard struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type Deck struct {
	Map     MapCard   `json:"map"`
	Cards   []Card    `json:"cards"`
	Skipped []Skipped `json:"skipped"`

	Meta Meta `json:"meta"`
}

// Meta describes what was analysed; filled in by TLAR, not by Claude.
type Meta struct {
	Repo         string         `json:"repo"`
	PR           int            `json:"pr,omitempty"`
	PRURL        string         `json:"pr_url,omitempty"`
	Branch       string         `json:"branch"`
	Base         string         `json:"base"`
	BaseSHA      string         `json:"base_sha"`
	HeadSHA      string         `json:"head_sha"`
	Scope        string         `json:"scope"`
	ChangedLines map[string]int `json:"changed_lines"`
	// AddedLines lists, per file, the line numbers (in the reviewed commit) added or changed by the PR.
	AddedLines  map[string][]int `json:"added_lines,omitempty"`
	CostUSD     float64          `json:"cost_usd"`
	DurationSec float64          `json:"duration_sec"`
}

// Coverage returns changed lines covered by cards and the total in scope.
func (d *Deck) Coverage(reviewed func(Card) bool) (covered, total int) {
	seen := map[string]bool{}
	for _, c := range d.Cards {
		if reviewed != nil && !reviewed(c) {
			continue
		}
		for _, f := range c.Files {
			seen[f] = true
		}
	}
	for f, n := range d.Meta.ChangedLines {
		total += n
		if seen[f] {
			covered += n
		}
	}
	return covered, total
}

// Schema is the JSON Schema passed to claude --json-schema.
const Schema = `{
  "type": "object",
  "required": ["map", "cards", "skipped"],
  "properties": {
    "map": {
      "type": "object",
      "required": ["title", "text"],
      "properties": {
        "title": {"type": "string"},
        "text": {"type": "string"}
      }
    },
    "cards": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["id", "kind", "change", "title", "summary", "mode", "verdict", "assessment", "sources", "heart", "call_sites", "members", "files", "priority", "suggested_tags"],
        "properties": {
          "id": {"type": "string"},
          "kind": {"type": "string", "enum": ["entrypoint", "worker", "service", "repository", "domain_model", "integration", "contract", "schema_migration", "dependency", "module_structure", "configuration", "ui_component", "test_strategy", "other"]},
          "change": {"type": "string", "enum": ["added", "modified", "removed"]},
          "title": {"type": "string"},
          "summary": {"type": "string"},
          "mode": {"type": "string", "enum": ["rule", "inferred_pattern", "new_ground", "contradiction"]},
          "verdict": {"type": "string", "enum": ["conforms", "deviates", "unclear"]},
          "assessment": {"type": "string"},
          "sources": {
            "type": "array",
            "items": {
              "type": "object",
              "required": ["path", "quote"],
              "properties": {"path": {"type": "string"}, "quote": {"type": "string"}}
            }
          },
          "heart": {"$ref": "#/$defs/location"},
          "call_sites": {"type": "array", "items": {"$ref": "#/$defs/location"}},
          "members": {"type": "array", "items": {"$ref": "#/$defs/location"}},
          "files": {"type": "array", "items": {"type": "string"}},
          "priority": {"type": "integer", "minimum": 1, "maximum": 5},
          "suggested_tags": {"type": "array", "items": {"type": "string"}}
        }
      }
    },
    "skipped": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["path", "reason"],
        "properties": {"path": {"type": "string"}, "reason": {"type": "string"}}
      }
    }
  },
  "$defs": {
    "location": {
      "type": "object",
      "required": ["path", "start_line", "end_line", "anchor"],
      "properties": {
        "path": {"type": "string"},
        "start_line": {"type": "integer"},
        "end_line": {"type": "integer"},
        "anchor": {"type": "string"},
        "label": {"type": "string"}
      }
    }
  }
}`
