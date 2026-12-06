package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const FileName = ".tlar.yaml"

type Scope struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
	Docs    []string `yaml:"docs"`
}

type Reports struct {
	Path   string `yaml:"path"`
	Commit *bool  `yaml:"commit"`
}

type Config struct {
	Base         string           `yaml:"base"`
	Language     string           `yaml:"language"`
	Model        string           `yaml:"model"`
	Timeout      string           `yaml:"timeout"`
	Docs         []string         `yaml:"docs"`
	Scopes       map[string]Scope `yaml:"scopes"`
	DefaultScope string           `yaml:"default_scope"`
	Tags         []string         `yaml:"tags"`
	Reports      Reports          `yaml:"reports"`

	raw []byte
}

var defaultDocs = []string{
	"CLAUDE.md",
	"AGENTS.md",
	"**/CLAUDE.md",
	".claude/rules/**/*.md",
	".claude/skills/**/SKILL.md",
	"docs/**/*.md",
}

var defaultTags = []string{
	"wrong layer",
	"too many responsibilities",
	"duplicates existing code",
	"naming",
	"inconsistent with the codebase",
}

// Load reads .tlar.yaml from the repository root. A missing file yields defaults.
func Load(repoRoot string) (*Config, error) {
	cfg := &Config{}
	raw, err := os.ReadFile(filepath.Join(repoRoot, FileName))
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("%s: %w", FileName, err)
		}
		cfg.raw = raw
	}
	cfg.applyDefaults()
	return cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Base == "" {
		c.Base = "main"
	}
	if c.Language == "" {
		c.Language = "en"
	}
	if c.Timeout == "" {
		c.Timeout = "20m"
	}
	if len(c.Docs) == 0 {
		c.Docs = defaultDocs
	}
	if len(c.Tags) == 0 {
		c.Tags = defaultTags
	}
	if c.Reports.Path == "" {
		c.Reports.Path = "docs/tlar/pr-{pr}/{sha}-{reviewer}.md"
	}
	if c.Reports.Commit == nil {
		t := true
		c.Reports.Commit = &t
	}
}

// Raw returns the config file bytes; used as part of the cache key.
func (c *Config) Raw() []byte { return c.raw }

// ResolveScope picks the scope by name, falling back to default_scope, then to the whole repo.
func (c *Config) ResolveScope(name string) (string, Scope, error) {
	if name == "" {
		name = c.DefaultScope
	}
	if name == "" {
		return "all", Scope{}, nil
	}
	s, ok := c.Scopes[name]
	if !ok {
		return "", Scope{}, fmt.Errorf("unknown scope %q (defined in %s: %v)", name, FileName, c.scopeNames())
	}
	return name, s, nil
}

func (c *Config) scopeNames() []string {
	names := make([]string, 0, len(c.Scopes))
	for n := range c.Scopes {
		names = append(names, n)
	}
	return names
}

const Template = `# TLAR configuration — https://github.com/pgalka0/tlar
base: main
language: en            # language of card texts and the report (e.g. en, pl)
# model: opus           # passed to claude --model; empty = Claude Code default
timeout: 20m

# Where the team's taste lives. TLAR judges changes against these files.
docs:
  - CLAUDE.md
  - AGENTS.md
  - "**/CLAUDE.md"
  - ".claude/rules/**/*.md"
  - ".claude/skills/**/SKILL.md"
  - "docs/**/*.md"

# Review areas, e.g. backend and frontend in a monorepo.
# scopes:
#   backend:
#     include: ["src/**"]
#     exclude: ["tests/**"]
#     docs: ["src/CLAUDE.md"]
#   frontend:
#     include: ["frontend/**"]
# default_scope: backend

# Fixed tags offered when you dislike a card (Claude adds 2-3 card-specific ones).
tags:
  - wrong layer
  - too many responsibilities
  - duplicates existing code
  - naming
  - inconsistent with the codebase

reports:
  # variables: {pr} {branch} {sha} {reviewer} {scope} {date}
  path: "docs/tlar/pr-{pr}/{sha}-{reviewer}.md"
  commit: true          # commit the report (never pushed)
`
