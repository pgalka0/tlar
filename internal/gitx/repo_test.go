package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "t@example.com"},
		{"config", "commit.gpgsign", "false"},
	} {
		if _, err := Run(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func write(t *testing.T, dir, path, content string) {
	t.Helper()
	p := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCommitFileLeavesOtherStagedChangesAlone(t *testing.T) {
	dir := tempRepo(t)
	write(t, dir, "a.py", "x = 1\n")
	Run(dir, "add", ".")
	Run(dir, "commit", "-qm", "init")

	write(t, dir, "a.py", "x = 2\n")
	Run(dir, "add", "a.py")
	write(t, dir, "docs/tlar/pr-1/abc-test.md", "# report\n")

	if _, err := CommitFile(dir, "docs/tlar/pr-1/abc-test.md", "tlar: review"); err != nil {
		t.Fatal(err)
	}
	files, _ := Run(dir, "show", "--name-only", "--format=", "HEAD")
	if strings.TrimSpace(files) != "docs/tlar/pr-1/abc-test.md" {
		t.Fatalf("commit contains %q", files)
	}
	staged, _ := Run(dir, "diff", "--cached", "--name-only")
	if strings.TrimSpace(staged) != "a.py" {
		t.Fatalf("a.py should stay staged, got %q", staged)
	}
}

func TestScopeAndReportsExcludedFromDiff(t *testing.T) {
	dir := tempRepo(t)
	write(t, dir, "backend/a.py", "x = 1\n")
	Run(dir, "add", ".")
	Run(dir, "commit", "-qm", "init")
	base, _ := HeadSHA(dir)
	Run(dir, "checkout", "-qb", "feature")
	write(t, dir, "backend/a.py", "x = 2\n")
	write(t, dir, "backend/tests/test_a.py", "assert True\n")
	write(t, dir, "frontend/app.ts", "export {}\n")
	write(t, dir, "docs/tlar/pr-1/old.md", "# old report\n")
	Run(dir, "add", ".")
	Run(dir, "commit", "-qm", "work")
	head, _ := HeadSHA(dir)

	specs := Pathspecs([]string{"backend/**", "docs/**"}, []string{"backend/tests/**", "docs/tlar/**"})
	got, err := Numstat(dir, base, head, specs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["backend/a.py"] == 0 {
		t.Fatalf("got %v", got)
	}
}
