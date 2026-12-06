package analyze

import "testing"

func TestReportsGlob(t *testing.T) {
	for tmpl, want := range map[string]string{
		"docs/tlar/pr-{pr}/{sha}-{reviewer}.md": "docs/tlar/**",
		"reviews/{pr}.md":                       "reviews/**",
		"{pr}.md":                               "",
	} {
		if got := ReportsGlob(tmpl); got != want {
			t.Errorf("ReportsGlob(%q)=%q want %q", tmpl, got, want)
		}
	}
}
