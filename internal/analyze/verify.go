package analyze

import (
	"fmt"
	"strings"

	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/gitx"
)

const maxSnippetLines = 40

// Verify checks every piece of evidence on the cards against the reviewed commit:
// files exist, line ranges fit, anchors are where Claude said, doc quotes are verbatim.
// Problems never drop a card; they surface as warnings so the reviewer knows what to trust.
func Verify(repo, sha string, d *cards.Deck) {
	files := fileReader{repo: repo, sha: sha, cache: map[string][]string{}}
	for i := range d.Cards {
		c := &d.Cards[i]
		c.Warnings = nil
		if c.Heart != nil {
			files.verify(c.Heart)
			if !c.Heart.Verified {
				c.Warnings = append(c.Warnings, "heart: "+c.Heart.Problem)
			}
		}
		for j := range c.CallSites {
			files.verify(&c.CallSites[j])
		}
		for j := range c.Members {
			files.verify(&c.Members[j])
		}
		for j := range c.Sources {
			s := &c.Sources[j]
			lines, err := files.get(s.Path)
			s.Verified = err == nil && containsNormalized(strings.Join(lines, "\n"), s.Quote)
			if !s.Verified {
				c.Warnings = append(c.Warnings, fmt.Sprintf("quote not found verbatim in %s", s.Path))
			}
		}
		kept := c.Files[:0]
		for _, f := range c.Files {
			if _, ok := d.Meta.ChangedLines[f]; ok {
				kept = append(kept, f)
			}
		}
		c.Files = kept
	}
	addUncovered(d)
	SortCards(d)
}

func addUncovered(d *cards.Deck) {
	seen := map[string]bool{}
	for _, c := range d.Cards {
		for _, f := range c.Files {
			seen[f] = true
		}
	}
	for _, s := range d.Skipped {
		seen[s.Path] = true
	}
	for f := range d.Meta.ChangedLines {
		if !seen[f] {
			d.Skipped = append(d.Skipped, cards.Skipped{Path: f, Reason: "not covered by any card"})
		}
	}
}

type fileReader struct {
	repo, sha string
	cache     map[string][]string
	errs      map[string]error
}

func (r *fileReader) get(path string) ([]string, error) {
	if l, ok := r.cache[path]; ok {
		return l, nil
	}
	if r.errs == nil {
		r.errs = map[string]error{}
	}
	if err, ok := r.errs[path]; ok {
		return nil, err
	}
	l, err := gitx.ShowFile(r.repo, r.sha, path)
	if err != nil {
		r.errs[path] = err
		return nil, err
	}
	r.cache[path] = l
	return l, nil
}

func (r *fileReader) verify(loc *cards.Location) {
	loc.Verified, loc.Problem, loc.Snippet = false, "", ""
	lines, err := r.get(loc.Path)
	if err != nil {
		loc.Problem = "file not found at reviewed commit: " + loc.Path
		return
	}
	n := len(lines)
	if loc.StartLine < 1 {
		loc.StartLine = 1
	}
	if loc.EndLine < loc.StartLine {
		loc.EndLine = loc.StartLine
	}
	if loc.StartLine > n {
		loc.Problem = fmt.Sprintf("line %d is past the end of %s (%d lines)", loc.StartLine, loc.Path, n)
		return
	}
	if loc.EndLine > n {
		loc.EndLine = n
	}

	if anchor := strings.TrimSpace(loc.Anchor); anchor != "" && !rangeContains(lines, loc.StartLine, loc.EndLine, anchor) {
		// The model often gets line numbers slightly wrong; re-anchor to the nearest match.
		if at := nearest(lines, anchor, loc.StartLine); at > 0 {
			span := loc.EndLine - loc.StartLine
			shift := at - loc.StartLine
			if at > loc.EndLine {
				shift = at - loc.EndLine
			}
			loc.StartLine = max(1, loc.StartLine+shift)
			loc.EndLine = min(n, loc.StartLine+span)
		} else {
			loc.Problem = fmt.Sprintf("anchor %q not found in %s", truncate(anchor, 40), loc.Path)
			return
		}
	}
	loc.Verified = true
	end := min(loc.EndLine, loc.StartLine+maxSnippetLines-1)
	loc.Snippet = strings.Join(lines[loc.StartLine-1:end], "\n")
}

func rangeContains(lines []string, start, end int, s string) bool {
	for i := start; i <= end; i++ {
		if strings.Contains(lines[i-1], s) {
			return true
		}
	}
	return false
}

func nearest(lines []string, s string, from int) int {
	best, bestDist := 0, 1<<30
	for i, l := range lines {
		if strings.Contains(l, s) {
			d := abs(i + 1 - from)
			if d < bestDist {
				best, bestDist = i+1, d
			}
		}
	}
	return best
}

func containsNormalized(hay, needle string) bool {
	norm := func(s string) string {
		s = strings.ToLower(s)
		for _, ch := range []string{"*", "`", "_", ">", "\""} {
			s = strings.ReplaceAll(s, ch, "")
		}
		return strings.Join(strings.Fields(s), " ")
	}
	n := norm(needle)
	return n != "" && strings.Contains(norm(hay), n)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
