// Package gitx wraps the git and gh commands TLAR needs.
package gitx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

func Run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

func trimmed(dir string, args ...string) (string, error) {
	out, err := Run(dir, args...)
	return strings.TrimSpace(out), err
}

func Root(dir string) (string, error) { return trimmed(dir, "rev-parse", "--show-toplevel") }

func CurrentBranch(dir string) string {
	b, _ := trimmed(dir, "branch", "--show-current")
	return b
}

func HeadSHA(dir string) (string, error) { return trimmed(dir, "rev-parse", "HEAD") }

func UserName(dir string) string {
	n, _ := trimmed(dir, "config", "user.name")
	if n == "" {
		return "unknown"
	}
	return n
}

// Target is the change set under review.
type Target struct {
	PR      int
	PRURL   string
	Branch  string
	Base    string
	BaseSHA string // merge base
	HeadSHA string
	// CheckedOut means the working tree is the reviewed branch, so the report may be committed to it.
	CheckedOut bool
}

type ghPR struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	HeadRefName string `json:"headRefName"`
	BaseRefName string `json:"baseRefName"`
	HeadRefOid  string `json:"headRefOid"`
	BaseRefOid  string `json:"baseRefOid"`
}

func ghPRView(dir string, pr string) (*ghPR, error) {
	args := []string{"pr", "view"}
	if pr != "" {
		args = append(args, pr)
	}
	args = append(args, "--json", "number,url,headRefName,baseRefName,headRefOid,baseRefOid")
	cmd := exec.Command("gh", args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("gh pr view: %s", strings.TrimSpace(errb.String()))
	}
	var p ghPR
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func hasObject(dir, sha string) bool {
	_, err := Run(dir, "cat-file", "-e", sha+"^{commit}")
	return err == nil
}

// ResolveTarget finds what to review: a PR given by number, or the current branch
// (with its PR when gh knows one).
func ResolveTarget(dir, prFlag, defaultBase string) (*Target, error) {
	head, err := HeadSHA(dir)
	if err != nil {
		return nil, err
	}
	branch := CurrentBranch(dir)

	if prFlag != "" {
		p, err := ghPRView(dir, prFlag)
		if err != nil {
			return nil, err
		}
		if !hasObject(dir, p.HeadRefOid) {
			if _, err := Run(dir, "fetch", "origin", fmt.Sprintf("pull/%d/head", p.Number)); err != nil {
				return nil, err
			}
		}
		if !hasObject(dir, p.BaseRefOid) {
			if _, err := Run(dir, "fetch", "origin", p.BaseRefName); err != nil {
				return nil, err
			}
		}
		mb, err := trimmed(dir, "merge-base", p.BaseRefOid, p.HeadRefOid)
		if err != nil {
			return nil, err
		}
		return &Target{
			PR: p.Number, PRURL: p.URL, Branch: p.HeadRefName, Base: p.BaseRefName,
			BaseSHA: mb, HeadSHA: p.HeadRefOid,
			CheckedOut: branch == p.HeadRefName && head == p.HeadRefOid,
		}, nil
	}

	t := &Target{Branch: branch, Base: defaultBase, HeadSHA: head, CheckedOut: branch != ""}
	if p, err := ghPRView(dir, ""); err == nil && p.HeadRefName == branch {
		t.PR, t.PRURL, t.Base = p.Number, p.URL, p.BaseRefName
	}
	baseRef := "origin/" + t.Base
	if _, err := Run(dir, "rev-parse", "--verify", "--quiet", baseRef); err != nil {
		baseRef = t.Base
	}
	mb, err := trimmed(dir, "merge-base", baseRef, head)
	if err != nil {
		return nil, fmt.Errorf("cannot find merge base with %s: %w", baseRef, err)
	}
	t.BaseSHA = mb
	if mb == head {
		return nil, fmt.Errorf("no changes: %s has nothing on top of %s", branchOr(branch, head), baseRef)
	}
	return t, nil
}

func branchOr(branch, sha string) string {
	if branch != "" {
		return branch
	}
	return sha[:7]
}

// Pathspecs turns scope include/exclude globs into git pathspecs.
func Pathspecs(include, exclude []string) []string {
	specs := []string{}
	for _, p := range include {
		specs = append(specs, ":(glob)"+p)
	}
	if len(specs) == 0 {
		specs = append(specs, ".")
	}
	for _, p := range exclude {
		specs = append(specs, ":(glob,exclude)"+p)
	}
	return specs
}

func Diff(dir, base, head string, specs []string) (string, error) {
	args := append([]string{"diff", "--no-color", "--no-ext-diff", "-U5", base, head, "--"}, specs...)
	return Run(dir, args...)
}

// Numstat returns added+deleted lines per changed file.
func Numstat(dir, base, head string, specs []string) (map[string]int, error) {
	args := append([]string{"diff", "--numstat", "--no-renames", base, head, "--"}, specs...)
	out, err := Run(dir, args...)
	if err != nil {
		return nil, err
	}
	res := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		a, _ := strconv.Atoi(parts[0])
		d, _ := strconv.Atoi(parts[1])
		n := a + d
		if n == 0 {
			n = 1 // binary file
		}
		res[parts[2]] = n
	}
	return res, nil
}

// ShowFile returns a file's lines at a commit.
func ShowFile(dir, sha, path string) ([]string, error) {
	out, err := Run(dir, "show", sha+":"+path)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimRight(out, "\n"), "\n"), nil
}

// ListFiles lists files at a commit matching any of the globs.
func ListFiles(dir, sha string, globs []string) ([]string, error) {
	out, err := Run(dir, "ls-tree", "-r", "--name-only", sha)
	if err != nil {
		return nil, err
	}
	res := []string{}
	for _, f := range strings.Split(strings.TrimSpace(out), "\n") {
		for _, g := range globs {
			if GlobMatch(g, f) {
				res = append(res, f)
				break
			}
		}
	}
	return res, nil
}

var globCache = map[string]*regexp.Regexp{}

// GlobMatch matches a path against a glob where ** spans directories.
func GlobMatch(glob, path string) bool {
	re, ok := globCache[glob]
	if !ok {
		var b strings.Builder
		b.WriteString("^")
		for i := 0; i < len(glob); i++ {
			c := glob[i]
			switch {
			case strings.HasPrefix(glob[i:], "**/"):
				b.WriteString("(?:.*/)?")
				i += 2
			case strings.HasPrefix(glob[i:], "**"):
				b.WriteString(".*")
				i++
			case c == '*':
				b.WriteString("[^/]*")
			case c == '?':
				b.WriteString("[^/]")
			default:
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		b.WriteString("$")
		re = regexp.MustCompile(b.String())
		globCache[glob] = re
	}
	return re.MatchString(path)
}

// AddWorktree checks out sha into dir as a detached worktree.
func AddWorktree(repo, dir, sha string) error {
	_, err := Run(repo, "worktree", "add", "--detach", "--force", dir, sha)
	return err
}

func RemoveWorktree(repo, dir string) {
	_, _ = Run(repo, "worktree", "remove", "--force", dir)
}

// CommitFile commits only the given file, leaving anything else staged untouched.
func CommitFile(dir, path, message string) (string, error) {
	if _, err := Run(dir, "add", "--", path); err != nil {
		return "", err
	}
	if _, err := Run(dir, "commit", "-m", message, "--only", "--", path); err != nil {
		return "", err
	}
	return trimmed(dir, "rev-parse", "--short", "HEAD")
}

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// AddedLines parses a unified diff into the new-side line numbers of added lines, per file.
func AddedLines(diff string) map[string][]int {
	res := map[string][]int{}
	var file string
	line := 0
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(l, "+++ "), "b/")
			if file == "/dev/null" {
				file = ""
			}
		case strings.HasPrefix(l, "--- "), strings.HasPrefix(l, "diff --git"):
		case strings.HasPrefix(l, "@@"):
			if m := hunkHeader.FindStringSubmatch(l); m != nil {
				line, _ = strconv.Atoi(m[1])
			}
		case file == "" || line == 0:
		case strings.HasPrefix(l, "+"):
			res[file] = append(res[file], line)
			line++
		case strings.HasPrefix(l, " "):
			line++
		}
	}
	return res
}
