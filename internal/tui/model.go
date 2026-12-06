// Package tui is the swipe interface: a map card, then one card per concept, then a summary.
package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/gitx"
	"github.com/pgalka0/tlar/internal/session"
)

type screen int

const (
	scrMap screen = iota
	scrCard
	scrTags
	scrNote
	scrSummary
)

type Options struct {
	Session  *session.Session
	RepoRoot string
	Tags     []string
	// OnDisk is false when the reviewed commit is not checked out (then the editor may show other content).
	OnDisk bool
}

type Model struct {
	o      Options
	s      *session.Session
	cards  []cards.Card
	scr    screen
	idx    int
	scroll int
	expand bool
	w, h   int

	tagOpts   []string
	tagSel    map[int]bool
	tagCursor int
	note      textinput.Model
	fromSum   bool

	sumCursor int
	flash     string
	quitArmed bool
	Save      bool

	files map[string][]string
}

func New(o Options) Model {
	ti := textinput.New()
	ti.Placeholder = "optional: one sentence why (enter to confirm)"
	ti.CharLimit = 400
	return Model{o: o, s: o.Session, cards: o.Session.Deck.Cards, note: ti, w: 100, h: 40, files: map[string][]string{}}
}

// Run shows the UI and reports whether the reviewer asked to save the report.
func Run(o Options) (bool, error) {
	final, err := tea.NewProgram(New(o)).Run()
	if err != nil {
		return false, err
	}
	return final.(Model).Save, nil
}

func (m Model) Init() tea.Cmd { return nil }

type editorDone struct{ err error }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case editorDone:
		if msg.err != nil {
			m.flash = "editor: " + msg.err.Error()
		}
		return m, nil
	case tea.MouseWheelMsg:
		if msg.Mouse().Button == tea.MouseWheelUp {
			m.scroll = max(0, m.scroll-3)
		} else {
			m.scroll += 3
		}
		return m, nil
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "ctrl+c" {
			if m.quitArmed {
				return m, tea.Quit
			}
			m.quitArmed = true
			m.flash = "press ctrl+c again to quit WITHOUT saving the report"
			return m, nil
		}
		m.quitArmed = false
		m.flash = ""
		switch m.scr {
		case scrMap:
			return m.updateMap(key)
		case scrCard:
			return m.updateCard(key)
		case scrTags:
			return m.updateTags(key)
		case scrNote:
			return m.updateNote(msg)
		case scrSummary:
			return m.updateSummary(key)
		}
	}
	return m, nil
}

func (m Model) updateMap(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter", "right", "space", "l":
		if len(m.cards) == 0 {
			m.scr = scrSummary
		} else {
			m.scr, m.idx, m.scroll = scrCard, 0, 0
		}
	case "q":
		m.scr = scrSummary
	}
	return m, nil
}

func (m Model) current() cards.Card { return m.cards[m.idx] }

func (m Model) advance() Model {
	m.scroll, m.expand = 0, false
	if m.fromSum {
		m.fromSum = false
		m.scr = scrSummary
		return m
	}
	m.idx++
	if m.idx >= len(m.cards) {
		m.idx = len(m.cards) - 1
		m.scr = scrSummary
		return m
	}
	m.scr = scrCard
	return m
}

func (m Model) decide(d session.Decision) Model {
	a := m.s.Answer(m.current().ID)
	a.Decision = d
	if d != session.Dislike {
		a.Tags, a.Note = nil, ""
	}
	return m.advance()
}

func (m Model) updateCard(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "right", "l":
		return m.decide(session.Like), nil
	case "left", "h":
		return m.openTags(), nil
	case "s", "*":
		return m.decide(session.Star), nil
	case "down", "j":
		return m.decide(session.Skip), nil
	case "up", "k", "m":
		m.expand = !m.expand
		m.scroll = 0
	case "pgdown", "ctrl+d", "space":
		m.scroll += max(1, m.bodyHeight()/2)
	case "pgup", "ctrl+u":
		m.scroll = max(0, m.scroll-max(1, m.bodyHeight()/2))
	case "b", "backspace":
		m.scroll, m.expand = 0, false
		if m.fromSum {
			m.fromSum = false
			m.scr = scrSummary
		} else if m.idx == 0 {
			m.scr = scrMap
		} else {
			m.idx--
		}
	case "o":
		return m, m.openEditor()
	case "q", "esc":
		m.fromSum = false
		m.scr = scrSummary
		m.sumCursor = m.idx
	}
	return m, nil
}

func (m Model) openTags() Model {
	c := m.current()
	seen := map[string]bool{}
	m.tagOpts = nil
	for _, t := range append(append([]string{}, c.SuggestedTags...), m.o.Tags...) {
		if t = strings.TrimSpace(t); t != "" && !seen[strings.ToLower(t)] {
			seen[strings.ToLower(t)] = true
			m.tagOpts = append(m.tagOpts, t)
		}
	}
	m.tagSel = map[int]bool{}
	prev := m.s.Answer(c.ID)
	for i, t := range m.tagOpts {
		for _, p := range prev.Tags {
			if p == t {
				m.tagSel[i] = true
			}
		}
	}
	m.tagCursor = 0
	m.note.SetValue(prev.Note)
	m.scr = scrTags
	return m
}

func (m Model) updateTags(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.tagCursor = max(0, m.tagCursor-1)
	case "down", "j":
		m.tagCursor = min(len(m.tagOpts)-1, m.tagCursor+1)
	case "space", "x":
		m.tagSel[m.tagCursor] = !m.tagSel[m.tagCursor]
	case "enter":
		m.scr = scrNote
		return m, m.note.Focus()
	case "esc":
		if m.fromSum {
			m.scr = scrSummary
			m.fromSum = false
		} else {
			m.scr = scrCard
		}
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			i := int(key[0] - '1')
			if i < len(m.tagOpts) {
				m.tagSel[i] = !m.tagSel[i]
				m.tagCursor = i
			}
		}
	}
	return m, nil
}

func (m Model) updateNote(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		a := m.s.Answer(m.current().ID)
		a.Decision = session.Dislike
		a.Tags = nil
		for i, t := range m.tagOpts {
			if m.tagSel[i] {
				a.Tags = append(a.Tags, t)
			}
		}
		a.Note = strings.TrimSpace(m.note.Value())
		m.note.Blur()
		return m.advance(), nil
	case "esc":
		m.note.Blur()
		m.scr = scrTags
		return m, nil
	}
	var cmd tea.Cmd
	m.note, cmd = m.note.Update(msg)
	return m, cmd
}

func (m Model) updateSummary(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		m.sumCursor = max(0, m.sumCursor-1)
	case "down", "j":
		m.sumCursor = min(len(m.cards)-1, m.sumCursor+1)
	case "enter":
		if len(m.cards) > 0 {
			m.idx, m.scr, m.fromSum, m.scroll, m.expand = m.sumCursor, scrCard, true, 0, false
		}
	case "e":
		if len(m.cards) > 0 {
			m.idx, m.fromSum = m.sumCursor, true
			return m.openTags(), nil
		}
	case "esc", "b":
		m.scr = scrCard
		if len(m.cards) == 0 {
			m.scr = scrMap
		}
	case "w":
		m.Save = true
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) openEditor() tea.Cmd {
	c := m.current()
	var l *cards.Location
	if c.Heart != nil && c.Heart.Path != "" {
		l = c.Heart
	} else if len(c.Members) > 0 {
		l = &c.Members[0]
	}
	if l == nil {
		return nil
	}
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	path := filepath.Join(m.o.RepoRoot, l.Path)
	fields := strings.Fields(editor)
	args := fields[1:]
	switch filepath.Base(fields[0]) {
	case "code", "cursor", "windsurf", "zed":
		args = append(args, "-g", fmt.Sprintf("%s:%d", path, l.StartLine))
	default:
		args = append(args, fmt.Sprintf("+%d", l.StartLine), path)
	}
	return tea.ExecProcess(exec.Command(fields[0], args...), func(err error) tea.Msg { return editorDone{err} })
}

func (m Model) fileLines(path string) []string {
	if l, ok := m.files[path]; ok {
		return l
	}
	l, err := gitx.ShowFile(m.o.RepoRoot, m.s.Deck.Meta.HeadSHA, path)
	if err != nil {
		l = nil
	}
	m.files[path] = l
	return l
}

func (m Model) bodyHeight() int { return max(3, m.h-4) }

func (m Model) View() tea.View {
	var content string
	switch m.scr {
	case scrMap:
		content = m.viewMap()
	case scrCard:
		content = m.viewCard()
	case scrTags, scrNote:
		content = m.viewTags()
	case scrSummary:
		content = m.viewSummary()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "tlar"
	return v
}

// frame lays out a header, a scrollable body and a footer to the window height.
func (m Model) frame(header, body, footer string) string {
	lines := strings.Split(body, "\n")
	bh := m.bodyHeight()
	maxScroll := max(0, len(lines)-bh)
	scroll := min(m.scroll, maxScroll)
	visible := lines[scroll:min(len(lines), scroll+bh)]
	for len(visible) < bh {
		visible = append(visible, "")
	}
	more := ""
	if scroll < maxScroll {
		more = sDim.Render(fmt.Sprintf("  ↓ %d more lines (pgdn / space)", maxScroll-scroll))
	}
	if m.flash != "" {
		more = sWarn.Render("  " + m.flash)
	}
	rule := sDim.Render(strings.Repeat("─", max(10, m.w)))
	return header + "\n" + rule + "\n" + strings.Join(visible, "\n") + "\n" + more + "\n" + footer
}

func (m Model) contentWidth() int { return max(40, min(m.w-2, 140)) }

func (m Model) viewMap() string {
	d := m.s.Deck
	w := m.contentWidth()
	var b strings.Builder
	b.WriteString(sTitle.Render(d.Map.Title) + "\n\n")
	b.WriteString(wrap(d.Map.Text, w) + "\n\n")
	covered, total := d.Coverage(nil)
	b.WriteString(sDim.Render(fmt.Sprintf("%d cards · cards cover %d%% of %d changed lines · %d files without a card",
		len(d.Cards), pct(covered, total), total, len(d.Skipped))) + "\n")
	modes := map[cards.Mode]int{}
	for _, c := range d.Cards {
		modes[c.Mode]++
	}
	b.WriteString(sDim.Render(fmt.Sprintf("judged by: %d written rules · %d inferred patterns · %d new ground · %d docs↔code contradictions",
		modes[cards.ModeRule], modes[cards.ModeInferred], modes[cards.ModeNewGround], modes[cards.ModeContradiction])))
	if !m.o.OnDisk {
		b.WriteString("\n\n" + sWarn.Render("The reviewed commit is not checked out: `o` opens the file as it is on disk now."))
	}
	head := m.s.Deck.Meta.Branch
	if m.s.Deck.Meta.PR > 0 {
		head = fmt.Sprintf("PR #%d · %s", m.s.Deck.Meta.PR, head)
	}
	header := badge("MAP", "#7aa2f7") + "  " + sTitle.Render(head) + sDim.Render(" @ "+short(m.s.Deck.Meta.HeadSHA)+" · scope "+m.s.Deck.Meta.Scope)
	return m.frame(header, b.String(), help("enter", "start", "q", "summary"))
}

func (m Model) viewCard() string {
	c := m.current()
	w := m.contentWidth()
	var b strings.Builder

	b.WriteString(wrap(c.Summary, w) + "\n\n")
	verdictColor := cText
	switch c.Verdict {
	case cards.VerdictDeviates:
		verdictColor = cRed
	case cards.VerdictConforms:
		verdictColor = cGreen
	}
	if c.Assessment != "" {
		b.WriteString(lipgloss.NewStyle().Foreground(verdictColor).Width(w).Render(strings.TrimSpace(c.Assessment)) + "\n")
	}
	for _, s := range c.Sources {
		mark := lipgloss.NewStyle().Foreground(cGreen).Render("✓")
		if !s.Verified {
			mark = sWarn.Render("?")
		}
		b.WriteString("\n" + mark + " " + sPath.Render(s.Path) + "\n")
		b.WriteString(lipgloss.NewStyle().Italic(true).Foreground(cDim).Width(w-4).PaddingLeft(4).Render("“"+strings.TrimSpace(s.Quote)+"”") + "\n")
	}
	for _, warn := range c.Warnings {
		b.WriteString(sWarn.Render("⚠ "+warn) + "\n")
	}

	if h := c.Heart; h != nil && h.Path != "" {
		b.WriteString("\n" + sSection.Render("Heart") + "  " + loc(*h) + "\n")
		if lines := m.fileLines(h.Path); h.Verified && lines != nil {
			from, to := h.StartLine, h.EndLine
			if m.expand {
				from, to = h.StartLine-12, h.EndLine+12
			} else if to-from > 30 {
				to = from + 30
			}
			b.WriteString(codeBlock(h.Path, lines, from, to, h.StartLine, h.EndLine, w, m.added(h.Path)) + "\n")
		} else if h.Problem != "" {
			b.WriteString(sWarn.Render("  "+h.Problem) + "\n")
		}
	}

	if len(c.Members) > 0 {
		b.WriteString("\n" + sSection.Render(fmt.Sprintf("Members (%d)", len(c.Members))) + "\n")
		for _, l := range c.Members {
			b.WriteString("• " + lipgloss.NewStyle().Foreground(cText).Render(l.Label) + "  " + loc(l) + "\n")
			if m.expand {
				b.WriteString(m.locationCode(l, w, false) + "\n")
			}
		}
	}

	if len(c.CallSites) > 0 {
		b.WriteString("\n" + sSection.Render("Called from") + "\n")
		for _, l := range c.CallSites {
			b.WriteString("→ " + loc(l))
			if l.Label != "" {
				b.WriteString("  " + sDim.Render(l.Label))
			}
			b.WriteString("\n" + m.locationCode(l, w, !m.expand) + "\n")
		}
	}

	if m.expand && len(c.Files) > 0 {
		b.WriteString("\n" + sSection.Render("Changed files on this card") + "\n")
		for _, f := range c.Files {
			b.WriteString(sDim.Render(fmt.Sprintf("  %s (%d lines)", f, m.s.Deck.Meta.ChangedLines[f])) + "\n")
		}
	}

	header := fmt.Sprintf("%s  %s  %s  %s",
		badge(kindLabel(c), "#c0caf5"), sTitle.Render(c.Title), modeBadge(c),
		sDim.Render(fmt.Sprintf("%d/%d · p%d", m.idx+1, len(m.cards), c.Priority)))
	if d := decisionBadge(m.s.Decision(c.ID)); d != "" {
		header += "  " + d
	}
	header = lipgloss.NewStyle().MaxWidth(m.w).Render(header)
	more := "more"
	if m.expand {
		more = "less"
	}
	footer := help("←", "dislike", "→", "like", "s", "★ pattern", "↓", "skip", "↑", more, "o", "open", "b", "back", "q", "finish")
	return m.frame(header, strings.TrimRight(b.String(), "\n"), footer)
}

// locationCode shows a location's code; compact shows only the anchor line.
func (m Model) locationCode(l cards.Location, w int, compact bool) string {
	lines := m.fileLines(l.Path)
	if !l.Verified || lines == nil {
		if l.Problem != "" {
			return sWarn.Render("    " + l.Problem)
		}
		return ""
	}
	from, to := l.StartLine, min(l.EndLine, l.StartLine+20)
	if compact {
		at := l.StartLine
		for i := l.StartLine; i <= l.EndLine && i <= len(lines); i++ {
			if l.Anchor != "" && strings.Contains(lines[i-1], strings.TrimSpace(l.Anchor)) {
				at = i
				break
			}
		}
		from, to = at, at
	}
	return codeBlock(l.Path, lines, from, to, 0, -1, w, m.added(l.Path))
}

func (m Model) added(path string) map[int]bool {
	set := map[int]bool{}
	for _, n := range m.s.Deck.Meta.AddedLines[path] {
		set[n] = true
	}
	return set
}

func (m Model) viewTags() string {
	c := m.current()
	var b strings.Builder
	b.WriteString(sTitle.Render("Why don't you like it?") + "\n\n")
	for i, t := range m.tagOpts {
		box := "[ ]"
		if m.tagSel[i] {
			box = lipgloss.NewStyle().Foreground(cRed).Render("[x]")
		}
		cursor := "  "
		if i == m.tagCursor && m.scr == scrTags {
			cursor = sKey.Render("› ")
		}
		num := " "
		if i < 9 {
			num = fmt.Sprint(i + 1)
		}
		label := t
		if i < len(c.SuggestedTags) {
			label += sDim.Render("  (suggested)")
		}
		b.WriteString(fmt.Sprintf("%s%s %s %s\n", cursor, sDim.Render(num), box, label))
	}
	b.WriteString("\n")
	if m.scr == scrNote {
		b.WriteString(m.note.View() + "\n")
	} else if v := m.note.Value(); v != "" {
		b.WriteString(sDim.Render("note: "+v) + "\n")
	}
	header := badge("👎 DISLIKE", "#f7768e") + "  " + sTitle.Render(c.Title)
	footer := help("1-9/space", "toggle", "↑↓", "move", "enter", "next", "esc", "back")
	if m.scr == scrNote {
		footer = help("enter", "save", "esc", "back to tags")
	}
	return m.frame(header, b.String(), footer)
}

func (m Model) viewSummary() string {
	d := m.s.Deck
	var b strings.Builder
	counts := map[session.Decision]int{}
	for _, c := range m.cards {
		counts[m.s.Decision(c.ID)]++
	}
	covered, total := d.Coverage(m.s.Reviewed)
	b.WriteString(fmt.Sprintf("👍 %d   👎 %d   ★ %d   skipped %d   unseen %d\n", counts[session.Like], counts[session.Dislike], counts[session.Star], counts[session.Skip], counts[session.None]))
	b.WriteString(sDim.Render(fmt.Sprintf("Reviewed cards cover %d%% of %d changed lines in scope.", pct(covered, total), total)) + "\n\n")
	cursorLine := 0
	for i, c := range m.cards {
		if i == m.sumCursor {
			cursorLine = strings.Count(b.String(), "\n")
		}
		cursor := "  "
		if i == m.sumCursor {
			cursor = sKey.Render("› ")
		}
		dec := decisionBadge(m.s.Decision(c.ID))
		if dec == "" {
			dec = sDim.Render("unseen")
		}
		b.WriteString(fmt.Sprintf("%s%s  %s\n", cursor, dec, c.Title))
		if a, ok := m.s.Answers[c.ID]; ok && a.Decision == session.Dislike {
			reason := strings.Join(a.Tags, ", ")
			if a.Note != "" {
				if reason != "" {
					reason += " — "
				}
				reason += a.Note
			}
			if reason == "" {
				reason = sWarn.Render("no reason yet: press e")
			}
			b.WriteString("      " + sDim.Render(reason) + "\n")
		}
	}
	header := badge("SUMMARY", "#7aa2f7") + "  " + sTitle.Render("Review the reasons, then write the report")
	footer := help("↑↓", "move", "enter", "open card", "e", "dislike / edit reason", "w", "write report & quit", "esc", "back", "ctrl+c×2", "quit w/o saving")
	m.scroll = max(0, cursorLine-m.bodyHeight()/2)
	return m.frame(header, b.String(), footer)
}

func pct(a, b int) int {
	if b == 0 {
		return 0
	}
	return a * 100 / b
}

func short(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
