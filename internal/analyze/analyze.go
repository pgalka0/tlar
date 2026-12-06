// Package analyze builds the deck: it collects the diff and docs, asks claude -p for cards,
// verifies their evidence and caches the result.
package analyze

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pgalka0/tlar/internal/cards"
	"github.com/pgalka0/tlar/internal/config"
	"github.com/pgalka0/tlar/internal/gitx"
)

const maxDocFiles = 800

type Options struct {
	RepoRoot  string
	Config    *config.Config
	Target    *gitx.Target
	ScopeName string
	Scope     config.Scope
	NoCache   bool
	// Progress receives short status lines while Claude works.
	Progress func(string)
}

// ReportsGlob turns the report path template into a glob excluded from the reviewed diff.
func ReportsGlob(tmpl string) string {
	if i := strings.Index(tmpl, "{"); i >= 0 {
		dir := filepath.Dir(tmpl[:i+1])
		if dir == "." {
			return ""
		}
		return dir + "/**"
	}
	return tmpl
}

func Run(ctx context.Context, o Options) (*cards.Deck, error) {
	progress := o.Progress
	if progress == nil {
		progress = func(string) {}
	}
	cfg, t := o.Config, o.Target

	exclude := append([]string{}, o.Scope.Exclude...)
	if g := ReportsGlob(cfg.Reports.Path); g != "" {
		exclude = append(exclude, g)
	}
	specs := gitx.Pathspecs(o.Scope.Include, exclude)

	diff, err := gitx.Diff(o.RepoRoot, t.BaseSHA, t.HeadSHA, specs)
	if err != nil {
		return nil, err
	}
	changed, err := gitx.Numstat(o.RepoRoot, t.BaseSHA, t.HeadSHA, specs)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return nil, fmt.Errorf("no changes in scope %q between %s and %s", o.ScopeName, short(t.BaseSHA), short(t.HeadSHA))
	}

	docs, err := gitx.ListFiles(o.RepoRoot, t.HeadSHA, append(append([]string{}, cfg.Docs...), o.Scope.Docs...))
	if err != nil {
		return nil, err
	}
	if len(docs) > maxDocFiles {
		docs = docs[:maxDocFiles]
	}

	key := cacheKey(cfg, o.ScopeName, diff)
	cachePath := cacheFile(o.RepoRoot, key)
	if !o.NoCache {
		if deck, err := loadDeck(cachePath); err == nil {
			progress("using cached deck")
			fillMeta(deck, o, changed, diff)
			return deck, nil
		}
	}

	prompt := buildPrompt(promptInput{
		Language: cfg.Language, Base: t.BaseSHA, Head: t.HeadSHA, Branch: t.Branch, PR: t.PR,
		Scope: o.ScopeName, ChangedLines: changed, DocFiles: docs, Diff: diff, Pathspecs: specs,
	})

	// Claude reads files from disk, so the disk must hold the reviewed commit.
	workDir := o.RepoRoot
	if head, _ := gitx.HeadSHA(o.RepoRoot); head != t.HeadSHA {
		wt, err := os.MkdirTemp("", "tlar-wt-")
		if err != nil {
			return nil, err
		}
		progress("checking out " + short(t.HeadSHA) + " into a temporary worktree")
		if err := gitx.AddWorktree(o.RepoRoot, wt, t.HeadSHA); err != nil {
			return nil, err
		}
		defer gitx.RemoveWorktree(o.RepoRoot, wt)
		workDir = wt
	}

	timeout, err := time.ParseDuration(cfg.Timeout)
	if err != nil {
		return nil, fmt.Errorf("timeout: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	deck, cost, err := callClaude(ctx, workDir, cfg.Model, prompt, progress)
	if err != nil {
		return nil, err
	}
	deck.Meta.CostUSD = cost
	deck.Meta.DurationSec = time.Since(start).Seconds()
	fillMeta(deck, o, changed, diff)

	progress("verifying evidence")
	Verify(o.RepoRoot, t.HeadSHA, deck)

	if err := saveDeck(cachePath, deck); err != nil {
		progress("warning: cache not saved: " + err.Error())
	}
	return deck, nil
}

func fillMeta(d *cards.Deck, o Options, changed map[string]int, diff string) {
	cost, dur := d.Meta.CostUSD, d.Meta.DurationSec
	d.Meta = cards.Meta{
		Repo: filepath.Base(o.RepoRoot), PR: o.Target.PR, PRURL: o.Target.PRURL,
		Branch: o.Target.Branch, Base: o.Target.Base, BaseSHA: o.Target.BaseSHA, HeadSHA: o.Target.HeadSHA,
		Scope: o.ScopeName, ChangedLines: changed, AddedLines: gitx.AddedLines(diff), CostUSD: cost, DurationSec: dur,
	}
}

type streamEvent struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
	TotalCostUSD     float64         `json:"total_cost_usd"`
}

func callClaude(ctx context.Context, dir, model, prompt string, progress func(string)) (*cards.Deck, float64, error) {
	args := []string{
		"-p",
		"--output-format", "stream-json", "--verbose",
		"--json-schema", cards.Schema,
		"--allowedTools", "Read", "Grep", "Glob",
		"Bash(git diff:*)", "Bash(git show:*)", "Bash(git log:*)", "Bash(git grep:*)", "Bash(ls:*)",
		"Bash(grep:*)", "Bash(rg:*)", "Bash(head:*)", "Bash(tail:*)", "Bash(wc:*)", "Bash(cat:*)",
		"--disallowedTools", "Edit", "Write", "NotebookEdit",
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, err
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, fmt.Errorf("starting claude: %w", err)
	}

	var final *streamEvent
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		var ev streamEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "assistant":
			for _, c := range ev.Message.Content {
				if c.Type == "tool_use" {
					progress(describeTool(c.Name, c.Input))
				}
			}
		case "result":
			e := ev
			final = &e
		}
	}
	waitErr := cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, 0, errors.New("claude timed out (raise `timeout` in .tlar.yaml)")
	}
	if final == nil {
		return nil, 0, fmt.Errorf("claude returned no result: %v %s", waitErr, strings.TrimSpace(stderr.String()))
	}
	if final.IsError || len(final.StructuredOutput) == 0 {
		return nil, final.TotalCostUSD, fmt.Errorf("claude failed (%s): %s", final.Subtype, truncate(final.Result, 500))
	}
	var deck cards.Deck
	if err := json.Unmarshal(final.StructuredOutput, &deck); err != nil {
		return nil, final.TotalCostUSD, fmt.Errorf("decoding deck: %w", err)
	}
	return &deck, final.TotalCostUSD, nil
}

func describeTool(name string, input json.RawMessage) string {
	var in map[string]any
	_ = json.Unmarshal(input, &in)
	for _, k := range []string{"file_path", "pattern", "command", "path"} {
		if v, ok := in[k].(string); ok {
			return name + " " + truncate(v, 90)
		}
	}
	if name == "StructuredOutput" {
		return "writing the deck"
	}
	return name
}

func cacheKey(cfg *config.Config, scope, diff string) string {
	h := sha256.New()
	for _, s := range []string{PromptVersion, cfg.Model, cfg.Language, scope, string(cfg.Raw()), diff} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

func cacheFile(repoRoot, key string) string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	rh := sha256.Sum256([]byte(repoRoot))
	return filepath.Join(base, "tlar", hex.EncodeToString(rh[:])[:12], key+".json")
}

func loadDeck(path string) (*cards.Deck, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d cards.Deck
	return &d, json.Unmarshal(raw, &d)
}

func saveDeck(path string, d *cards.Deck) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// SortCards orders cards by priority, keeping Claude's order within a priority.
func SortCards(d *cards.Deck) {
	sort.SliceStable(d.Cards, func(i, j int) bool { return d.Cards[i].Priority > d.Cards[j].Priority })
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
