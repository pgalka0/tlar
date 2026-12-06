package gitx

import (
	"reflect"
	"testing"
)

func TestAddedLines(t *testing.T) {
	diff := `diff --git a/x.py b/x.py
--- a/x.py
+++ b/x.py
@@ -1,3 +1,4 @@
 a
-b
+B
+C
 d
@@ -10,2 +11,3 @@ def f():
 x
+y
 z
diff --git a/old.py b/old.py
--- a/old.py
+++ /dev/null
@@ -1 +0,0 @@
-gone
`
	got := AddedLines(diff)
	want := map[string][]int{"x.py": {2, 3, 12}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		glob, path string
		want       bool
	}{
		{"**/CLAUDE.md", "CLAUDE.md", true},
		{"**/CLAUDE.md", "src/a/CLAUDE.md", true},
		{"docs/**/*.md", "docs/adr/1.md", true},
		{"docs/**/*.md", "docs/1.md", true},
		{"src/*.py", "src/a/b.py", false},
		{".claude/skills/**/SKILL.md", ".claude/skills/x/SKILL.md", true},
	}
	for _, c := range cases {
		if got := GlobMatch(c.glob, c.path); got != c.want {
			t.Errorf("GlobMatch(%q,%q)=%v", c.glob, c.path, got)
		}
	}
}
