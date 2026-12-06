package tui

import (
	"bytes"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/session"
)

var (
	cAccent = lipgloss.Color("#7aa2f7")
	cGreen  = lipgloss.Color("#9ece6a")
	cRed    = lipgloss.Color("#f7768e")
	cYellow = lipgloss.Color("#e0af68")
	cPurple = lipgloss.Color("#bb9af7")
	cOrange = lipgloss.Color("#ff9e64")
	cDim    = lipgloss.Color("#737aa2")
	cText   = lipgloss.Color("#c0caf5")

	sTitle   = lipgloss.NewStyle().Bold(true).Foreground(cText)
	sDim     = lipgloss.NewStyle().Foreground(cDim)
	sSection = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sWarn    = lipgloss.NewStyle().Foreground(cOrange)
	sKey     = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sPath    = lipgloss.NewStyle().Foreground(cPurple)
)

func badge(text string, bg any) string {
	st := lipgloss.NewStyle().Bold(true).Padding(0, 1).Foreground(lipgloss.Color("#1a1b26"))
	switch c := bg.(type) {
	case string:
		st = st.Background(lipgloss.Color(c))
	default:
		st = st.Background(cAccent)
	}
	return st.Render(text)
}

func kindLabel(c cards.Card) string {
	prefix := map[string]string{"added": "NEW", "modified": "CHANGED", "removed": "REMOVED"}[c.Change]
	k := strings.ToUpper(strings.ReplaceAll(c.Kind, "_", " "))
	return strings.TrimSpace(prefix + " " + k)
}

func modeBadge(c cards.Card) string {
	switch c.Mode {
	case cards.ModeRule:
		if c.Verdict == cards.VerdictDeviates {
			return badge("RULE · DEVIATES", "#f7768e")
		}
		return badge("RULE · CONFORMS", "#9ece6a")
	case cards.ModeInferred:
		if c.Verdict == cards.VerdictDeviates {
			return badge("PATTERN · DEVIATES", "#ff9e64")
		}
		return badge("PATTERN · CONFORMS", "#e0af68")
	case cards.ModeNewGround:
		return badge("NEW GROUND", "#bb9af7")
	case cards.ModeContradiction:
		return badge("DOCS ↔ CODE", "#ff9e64")
	}
	return badge(string(c.Mode), "#7aa2f7")
}

func decisionBadge(d session.Decision) string {
	switch d {
	case session.Like:
		return lipgloss.NewStyle().Foreground(cGreen).Bold(true).Render("👍 liked")
	case session.Dislike:
		return lipgloss.NewStyle().Foreground(cRed).Bold(true).Render("👎 disliked")
	case session.Star:
		return lipgloss.NewStyle().Foreground(cYellow).Bold(true).Render("★ pattern")
	case session.Skip:
		return sDim.Render("skipped")
	}
	return ""
}

func wrap(s string, w int) string {
	return lipgloss.NewStyle().Width(w).Render(strings.TrimSpace(s))
}

// highlight returns syntax-highlighted lines of code; the number of lines is preserved.
func highlight(path, code string) []string {
	lexer := lexers.Match(path)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	it, err := lexer.Tokenise(nil, code)
	if err != nil {
		return strings.Split(code, "\n")
	}
	var buf bytes.Buffer
	if err := formatters.Get("terminal16m").Format(&buf, styles.Get("tokyonight-night"), it); err != nil {
		return strings.Split(code, "\n")
	}
	out := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	want := len(strings.Split(code, "\n"))
	for len(out) < want {
		out = append(out, "")
	}
	return out[:want]
}

// codeBlock renders lines [from, to] of a file with a gutter: "+" marks lines the PR added,
// a bar marks lines in [markFrom, markTo].
func codeBlock(path string, lines []string, from, to, markFrom, markTo, width int, added map[int]bool) string {
	if from < 1 {
		from = 1
	}
	if to > len(lines) {
		to = len(lines)
	}
	if from > to {
		return ""
	}
	hl := highlight(path, strings.Join(lines[from-1:to], "\n"))
	gw := len(fmt.Sprint(to))
	var b strings.Builder
	for i, l := range hl {
		n := from + i
		mark := "  "
		num := sDim.Render(fmt.Sprintf("%*d", gw, n))
		if n >= markFrom && n <= markTo {
			mark = lipgloss.NewStyle().Foreground(cAccent).Render("▌ ")
			num = lipgloss.NewStyle().Foreground(cText).Render(fmt.Sprintf("%*d", gw, n))
		}
		plus := " "
		if added[n] {
			plus = lipgloss.NewStyle().Foreground(cGreen).Bold(true).Render("+")
		}
		line := num + plus + mark + l
		b.WriteString(lipgloss.NewStyle().MaxWidth(width).Render(line))
		b.WriteString("\x1b[0m\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func loc(l cards.Location) string {
	if l.EndLine > l.StartLine {
		return sPath.Render(fmt.Sprintf("%s:%d-%d", l.Path, l.StartLine, l.EndLine))
	}
	return sPath.Render(fmt.Sprintf("%s:%d", l.Path, l.StartLine))
}

func help(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, sKey.Render(pairs[i])+" "+sDim.Render(pairs[i+1]))
	}
	return strings.Join(parts, sDim.Render("  ·  "))
}
