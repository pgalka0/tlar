package session

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pgalka0/tlar/internal/cards"
)

var texts = map[string]map[string]string{
	"en": {
		"title":        "TLAR review",
		"fixes":        "1. Fixes for this PR",
		"fixes_hint":   "For the coding agent: change the code below so the reviewer would accept it.",
		"missing":      "2. Missing rules",
		"missing_hint": "No written rule covers these concepts. The reviewer's decision should become one in the docs.",
		"change":       "3. Rules to change",
		"change_hint":  "The reviewer disagrees with an existing rule.",
		"contra":       "4. Docs ↔ code contradictions",
		"approved":     "5. Approved",
		"coverage":     "6. Coverage",
		"none":         "_None._",
		"decision":     "Decision",
		"reason":       "Reviewer's reason",
		"tags":         "Tags",
		"where":        "Where",
		"rule":         "Rule",
		"pattern":      "Pattern",
		"assessment":   "Assessment",
		"reviewed":     "Reviewed cards",
		"lines":        "Changed lines covered by reviewed cards",
		"unreviewed":   "Not reviewed",
		"skipped":      "Files without a card",
		"dislike_rule": "disliked although the code follows the rule → the rule is wrong",
		"star_rule":    "starred a deviation → the deviation is better than the rule",
	},
	"pl": {
		"title":        "Przegląd TLAR",
		"fixes":        "1. Poprawki do PR-a",
		"fixes_hint":   "Dla agenta kodującego: zmień poniższy kod tak, żeby recenzent go zaakceptował.",
		"missing":      "2. Brakujące reguły",
		"missing_hint": "Żadna spisana reguła nie obejmuje tych konceptów. Decyzja recenzenta powinna trafić do docs.",
		"change":       "3. Reguły do zmiany",
		"change_hint":  "Recenzent nie zgadza się z istniejącą regułą.",
		"contra":       "4. Sprzeczności docs ↔ kod",
		"approved":     "5. Zaakceptowane",
		"coverage":     "6. Pokrycie",
		"none":         "_Brak._",
		"decision":     "Decyzja",
		"reason":       "Powód recenzenta",
		"tags":         "Tagi",
		"where":        "Gdzie",
		"rule":         "Reguła",
		"pattern":      "Wzorzec",
		"assessment":   "Ocena",
		"reviewed":     "Przejrzane karty",
		"lines":        "Zmienione linie objęte przejrzanymi kartami",
		"unreviewed":   "Nieprzejrzane",
		"skipped":      "Pliki bez karty",
		"dislike_rule": "odrzucone, choć kod jest zgodny z regułą → reguła jest zła",
		"star_rule":    "gwiazdka przy odstępstwie → odstępstwo jest lepsze niż reguła",
	},
}

func t(lang, key string) string {
	if m, ok := texts[lang]; ok {
		return m[key]
	}
	return texts["en"][key]
}

var decisionIcon = map[Decision]string{Like: "👍 like", Dislike: "👎 dislike", Star: "★ pattern", Skip: "skip"}

// Render writes the report as Markdown with YAML frontmatter.
func (s *Session) Render(lang string) string {
	d := s.Deck
	m := d.Meta
	var b strings.Builder

	counts := map[Decision]int{}
	for _, c := range d.Cards {
		counts[s.Decision(c.ID)]++
	}
	covered, total := d.Coverage(s.Reviewed)

	b.WriteString("---\n")
	fmt.Fprintf(&b, "tlar: 1\n")
	if m.PR > 0 {
		fmt.Fprintf(&b, "pr: %d\npr_url: %s\n", m.PR, m.PRURL)
	}
	fmt.Fprintf(&b, "branch: %s\nbase: %s\nbase_sha: %s\nhead_sha: %s\nscope: %s\n", m.Branch, m.Base, m.BaseSHA, m.HeadSHA, m.Scope)
	fmt.Fprintf(&b, "reviewer: %s\ndate: %s\n", s.Reviewer, s.Started.Format(time.RFC3339))
	fmt.Fprintf(&b, "cards: {total: %d, like: %d, dislike: %d, star: %d, skip: %d, unseen: %d}\n",
		len(d.Cards), counts[Like], counts[Dislike], counts[Star], counts[Skip], counts[None])
	fmt.Fprintf(&b, "coverage: {changed_lines: %d, reviewed_lines: %d}\n", total, covered)
	b.WriteString("decisions:\n")
	for _, c := range d.Cards {
		if s.Reviewed(c) {
			a := s.Answers[c.ID]
			fmt.Fprintf(&b, "  - {id: %s, decision: %s", strconv.Quote(c.ID), a.Decision)
			if len(a.Tags) > 0 {
				q := make([]string, len(a.Tags))
				for i, tg := range a.Tags {
					q[i] = strconv.Quote(tg)
				}
				fmt.Fprintf(&b, ", tags: [%s]", strings.Join(q, ", "))
			}
			b.WriteString("}\n")
		}
	}
	b.WriteString("---\n\n")

	head := m.Branch
	if m.PR > 0 {
		head = fmt.Sprintf("PR #%d (%s)", m.PR, m.Branch)
	}
	fmt.Fprintf(&b, "# %s: %s @ %s\n\n", t(lang, "title"), head, shortSHA(m.HeadSHA))
	if d.Map.Title != "" || d.Map.Text != "" {
		fmt.Fprintf(&b, "> **%s**\n>\n", d.Map.Title)
		for _, l := range strings.Split(strings.TrimSpace(d.Map.Text), "\n") {
			fmt.Fprintf(&b, "> %s\n", l)
		}
		b.WriteString("\n")
	}

	byBucket := map[Bucket][]cards.Card{}
	for _, c := range d.Cards {
		if !s.Reviewed(c) {
			continue
		}
		for _, bk := range Buckets(c, s.Decision(c.ID)) {
			byBucket[bk] = append(byBucket[bk], c)
		}
	}

	section := func(titleKey, hintKey string, list []cards.Card, full bool) {
		fmt.Fprintf(&b, "## %s\n\n", t(lang, titleKey))
		if hintKey != "" {
			fmt.Fprintf(&b, "%s\n\n", t(lang, hintKey))
		}
		if len(list) == 0 {
			fmt.Fprintf(&b, "%s\n\n", t(lang, "none"))
			return
		}
		for _, c := range list {
			if full {
				s.writeCard(&b, lang, c)
			} else {
				fmt.Fprintf(&b, "- **%s** `%s` — %s\n", c.Title, c.ID, oneLine(c.Summary))
			}
		}
		if !full {
			b.WriteString("\n")
		}
	}
	section("fixes", "fixes_hint", byBucket[Fix], true)
	section("missing", "missing_hint", byBucket[MissingRule], true)
	section("change", "change_hint", byBucket[RuleChange], true)
	section("contra", "", byBucket[Contradiction], true)
	section("approved", "", byBucket[Approved], false)

	fmt.Fprintf(&b, "## %s\n\n", t(lang, "coverage"))
	reviewed := counts[Like] + counts[Dislike] + counts[Star]
	fmt.Fprintf(&b, "- %s: %d / %d\n", t(lang, "reviewed"), reviewed, len(d.Cards))
	fmt.Fprintf(&b, "- %s: %d / %d (%d%%)\n", t(lang, "lines"), covered, total, percent(covered, total))
	var unseen []string
	for _, c := range d.Cards {
		if !s.Reviewed(c) {
			unseen = append(unseen, fmt.Sprintf("  - %s `%s` (priority %d)", c.Title, c.ID, c.Priority))
		}
	}
	if len(unseen) > 0 {
		fmt.Fprintf(&b, "- %s:\n%s\n", t(lang, "unreviewed"), strings.Join(unseen, "\n"))
	}
	if len(d.Skipped) > 0 {
		sk := append([]cards.Skipped{}, d.Skipped...)
		sort.Slice(sk, func(i, j int) bool { return sk[i].Path < sk[j].Path })
		fmt.Fprintf(&b, "- %s:\n", t(lang, "skipped"))
		for _, x := range sk {
			fmt.Fprintf(&b, "  - `%s` — %s\n", x.Path, x.Reason)
		}
	}
	return b.String()
}

func (s *Session) writeCard(b *strings.Builder, lang string, c cards.Card) {
	a := s.Answers[c.ID]
	fmt.Fprintf(b, "### %s\n\n", c.Title)
	fmt.Fprintf(b, "`%s` · %s · %s/%s · %s: **%s**\n\n", c.ID, c.Kind, c.Mode, c.Verdict, t(lang, "decision"), decisionIcon[a.Decision])
	if c.Mode == cards.ModeRule && a.Decision == Dislike && c.Verdict == cards.VerdictConforms {
		fmt.Fprintf(b, "_%s_\n\n", t(lang, "dislike_rule"))
	}
	if c.Mode == cards.ModeRule && a.Decision == Star && c.Verdict == cards.VerdictDeviates {
		fmt.Fprintf(b, "_%s_\n\n", t(lang, "star_rule"))
	}
	if len(a.Tags) > 0 || a.Note != "" {
		fmt.Fprintf(b, "- **%s**:", t(lang, "reason"))
		if len(a.Tags) > 0 {
			fmt.Fprintf(b, " %s", strings.Join(a.Tags, ", "))
		}
		if a.Note != "" {
			if len(a.Tags) > 0 {
				b.WriteString(" —")
			}
			fmt.Fprintf(b, " %s", a.Note)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(b, "- %s\n", oneLine(c.Summary))
	if c.Assessment != "" {
		fmt.Fprintf(b, "- **%s**: %s\n", t(lang, "assessment"), oneLine(c.Assessment))
	}
	var where []string
	seen := map[string]bool{}
	add := func(l cards.Location, label string) {
		k := fmt.Sprintf("%s:%d", l.Path, l.StartLine)
		if l.Path == "" || seen[k] {
			return
		}
		seen[k] = true
		s := "`" + k
		if l.EndLine > l.StartLine {
			s += fmt.Sprintf("-%d", l.EndLine)
		}
		s += "`"
		if label != "" {
			s += " (" + label + ")"
		}
		where = append(where, s)
	}
	if c.Heart != nil {
		add(*c.Heart, "")
	}
	for _, l := range c.Members {
		add(l, l.Label)
	}
	for _, l := range c.CallSites {
		add(l, l.Label)
	}
	if len(where) > 0 {
		fmt.Fprintf(b, "- **%s**: %s\n", t(lang, "where"), strings.Join(where, ", "))
	}
	label := t(lang, "rule")
	if c.Mode == cards.ModeInferred {
		label = t(lang, "pattern")
	}
	for _, src := range c.Sources {
		fmt.Fprintf(b, "- **%s**: `%s` — \"%s\"\n", label, src.Path, oneLine(src.Quote))
	}
	b.WriteString("\n")
}

// Save renders the report path template, writes the report and returns its repo-relative path.
func (s *Session) Save(repoRoot, tmpl, lang string) (string, error) {
	m := s.Deck.Meta
	pr := slug(m.Branch)
	if m.PR > 0 {
		pr = strconv.Itoa(m.PR)
	}
	r := strings.NewReplacer(
		"{pr}", pr,
		"{branch}", slug(m.Branch),
		"{sha}", shortSHA(m.HeadSHA),
		"{reviewer}", slug(s.Reviewer),
		"{scope}", slug(m.Scope),
		"{date}", s.Started.Format("2006-01-02"),
	)
	rel := filepath.Clean(r.Replace(tmpl))
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("reports.path must stay inside the repository: %s", rel)
	}
	abs := filepath.Join(repoRoot, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return rel, os.WriteFile(abs, []byte(s.Render(lang)), 0o644)
}

var nonSlug = regexp.MustCompile(`[^a-z0-9._-]+`)

func slug(s string) string {
	s = nonSlug.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "unknown"
	}
	return s
}

func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func percent(a, b int) int {
	if b == 0 {
		return 0
	}
	return a * 100 / b
}
