# TLAR — Tinder Like Agent Reviewer

🇬🇧 English · 🇵🇱 [Polski](README.pl.md)

**Review the architecture of a pull request in a few minutes, card by card, in your terminal.**

When an agent writes the code and another agent reviews it, the human question is left open:
*is the architecture going in the direction we want?* Reading a 40-file PR on GitHub to answer it
takes too long, and the important decisions drown in noise.

TLAR takes the diff of your branch (or any PR), asks [Claude Code](https://claude.com/claude-code)
to extract the **concepts** it introduces — a new worker, repository, endpoint, dependency between
modules, contract, migration — and to judge each one against **your team's docs** (CLAUDE.md,
rules, skills, ADRs). You swipe: like, dislike (with a reason), or ★ "this should be the pattern".
TLAR writes a Markdown report you hand to the coding agent, and commits it to the branch.

```
 NEW WORKER   SyncInvoicesWorker   RULE · DEVIATES   3/9 · p5
───────────────────────────────────────────────────────────────
Pulls invoices from API X every 5 minutes and stores them via InvoiceRepo.
The only worker in the project scheduled by cron instead of the queue.

✓ docs/workers.md
    “Workers are started from the queue, never from cron.”

Heart  backend/workers/sync_invoices.py:18-34
18 ▌ def perform(self, since: datetime) -> None:
19+▌     invoices = self.client.fetch(since)     ← "+" = added in this PR
   …
Called from
→ backend/config/schedule.py:14  registered in the cron table
───────────────────────────────────────────────────────────────
← dislike  ·  → like  ·  s ★ pattern  ·  ↓ skip  ·  ↑ more  ·  o open  ·  q finish
```

## How it works

1. **Diff**: the branch against its merge base, limited to a scope (e.g. backend only).
2. **Analysis**: `claude -p` (headless Claude Code, read-only tools) reads the diff, the code
   around it and your docs, and returns a deck of cards as structured JSON.
3. **Verification**: every file, line range and doc quote on a card is checked against the
   reviewed commit; what cannot be verified is flagged on the card.
4. **Review**: a map card with the shape of the whole change, then concept cards, most important
   first. Stop whenever you like; TLAR tells you what you did not cover.
5. **Report**: your decisions become a Markdown report per PR, committed to the branch (never
   pushed).

The team's taste is meant to live in the docs. Each card says **what it was judged against**:

| Badge | Meaning |
|---|---|
| `RULE · CONFORMS / DEVIATES` | a written rule covers this; the card quotes it |
| `PATTERN · CONFORMS / DEVIATES` | no rule, but existing code shows a clear pattern ("11 of 12 workers…") |
| `NEW GROUND` | no rule, no pattern: your decision sets a precedent |
| `DOCS ↔ CODE` | the docs and the code disagree |

## Requirements

| Tool | Why | Check |
|---|---|---|
| Go (version in `go.mod`) | build | `go version` |
| [Claude Code](https://claude.com/claude-code), signed in | analysis | `claude --version` |
| git | diff, committing the report | `git --version` |
| [gh](https://cli.github.com), signed in (optional) | PR detection, `--pr N` | `gh auth status` |

Without `gh`, TLAR compares the branch with `base` from the config and simply does not know the PR
number.

**Cost**: analysis uses your Claude Code account. A medium PR (~30 files) takes 1–3 minutes and
roughly $1 of usage. The deck is cached per diff, so re-opening the same changes is instant and free.

## Install

```bash
go install github.com/pgalka0/tlar/cmd/tlar@latest   # installs into $(go env GOPATH)/bin
tlar version
```

Make sure `$(go env GOPATH)/bin` is on your `PATH`. From source:

```bash
git clone https://github.com/pgalka0/tlar.git && cd tlar
make install          # builds and copies to ~/.local/bin (change with: make install BIN=/usr/local/bin)
```

## Quick start

```bash
cd your-repo
tlar init                 # optional: writes a commented .tlar.yaml
git checkout feature-branch
tlar
```

### Commands

```bash
tlar                          # review the current branch (its PR is detected via gh)
tlar --scope frontend         # another scope from .tlar.yaml
tlar --pr 42                  # any PR without checking it out (report is written, not committed)
tlar --no-cache               # analyse again even if the diff did not change
tlar -C path/to/repo          # run for another directory
tlar analyze --pr 42 > deck.json   # just the deck as JSON, no UI
tlar init | version | help
```

### Keys

| Key | Action |
|---|---|
| `→` / `l` | like |
| `←` / `h` | dislike → pick reasons (`1-9` / `space`), `enter`, optional sentence, `enter` |
| `s` | ★ this should be the pattern |
| `↓` / `j` | skip (no decision) |
| `↑` / `k` | more context: wider code, all members, changed files |
| `space` / `pgdn` / `pgup` / mouse wheel | scroll the card |
| `o` | open the card's code in `$VISUAL` / `$EDITOR` (VS Code / Cursor / Zed get `-g file:line`) |
| `b` | previous card |
| `q` | finish → summary |
| `w` (summary) | write the report and quit |
| `ctrl+c` ×2 | quit without saving |

## Configuration: `.tlar.yaml`

Put it in the root of the reviewed repository. Everything is optional.

```yaml
base: main
language: en                 # language of card texts and the report (e.g. en, pl)
# model: opus                # passed to `claude --model`; empty = Claude Code default
timeout: 20m

docs:                        # where the team's taste lives; cards are judged against these
  - CLAUDE.md
  - "**/CLAUDE.md"
  - ".claude/rules/**/*.md"
  - ".claude/skills/**/SKILL.md"
  - "docs/adr/**/*.md"       # leave out outdated docs (e.g. an archive of old plans)

scopes:                      # review areas, e.g. in a monorepo
  backend:
    include: ["src/**", "tests/**"]
    exclude: ["src/**/generated/**"]
    docs: ["src/CLAUDE.md"]  # extra docs for this scope only
  frontend:
    include: ["frontend/**"]
default_scope: backend

tags:                        # fixed dislike reasons; Claude adds 2-3 specific to each card
  - wrong layer
  - too many responsibilities
  - naming

reports:
  path: "docs/tlar/pr-{pr}/{sha}-{reviewer}.md"   # {pr} {branch} {sha} {reviewer} {scope} {date}
  commit: true                                    # commit the report to the branch; never pushed
```

## What your swipe means

The same swipe means different things depending on the card's mode, and that decides where it
lands in the report:

| Card | ← dislike | ★ |
|---|---|---|
| rule, code conforms | **the rule is wrong** → "Rules to change" | — |
| rule, code deviates | fix in this PR → "Fixes" | the deviation is better → "Rules to change" |
| pattern / new ground | fix in this PR + **missing rule** | candidate rule → "Missing rules" |
| docs ↔ code | fix in this PR + "Contradictions" | "Contradictions" |

If two people swipe the same card differently, either someone does not know the docs, or a rule
is missing and should be written down.

## The report

Written to `reports.path`, e.g. `docs/tlar/pr-42/a1b2c3d-jane-doe.md`. YAML frontmatter (PR, SHAs,
reviewer, decisions by card id), then:

1. **Fixes for this PR**: for the coding agent, with `file:line` and your reason
2. **Missing rules**: decisions that should become docs
3. **Rules to change**: you disagree with an existing rule
4. **Docs ↔ code contradictions**
5. **Approved**
6. **Coverage**: how many cards and what share of changed lines you reviewed, and what you did not

Hand it to the coding agent:

```bash
claude "Apply the fixes from docs/tlar/pr-42/a1b2c3d-jane-doe.md (section 1)"
```

The report commit contains only the report file (anything else you have staged is left alone) and
is never pushed. The reports directory is excluded from the analysed diff, so committing a report
does not invalidate the cache.

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `no changes: … has nothing on top of origin/main` | no commits on top of base; `git fetch`, or check `base` |
| `no changes in scope "backend"` | the changes are outside the scope's `include`; use `--scope` or edit `.tlar.yaml` |
| `claude timed out` | a large PR; raise `timeout:` in `.tlar.yaml` |
| `claude failed (…)` | check that `claude -p "hi"` works in that directory (sign-in, limits) |
| `report not committed: the reviewed branch is not checked out` | you used `--pr N` without checking it out; commit or delete the report yourself |
| warning about uncommitted changes | only commits are reviewed; commit first or ignore |
| a card looks wrong or stale | `tlar --no-cache` |

The deck cache lives in `~/Library/Caches/tlar/` (macOS) or `~/.cache/tlar/` (Linux) and is safe
to delete.

## Privacy

TLAR sends your diff, and whatever files Claude Code decides to read in the repository, to Claude
through your own Claude Code installation, under your account's terms. Nothing else leaves your
machine. Claude runs with read-only tools (`Read`, `Grep`, `Glob`, read-only `git`/shell commands);
editing tools are disallowed.

## Development

```bash
make build            # bin/tlar
make test             # go vet + tests
```

```
cmd/tlar/            CLI: flags, progress, saving and committing the report
internal/config/     .tlar.yaml and defaults
internal/gitx/       git/gh: target resolution, diff, scope pathspecs, commit
internal/analyze/    prompt, claude -p (stream-json + JSON Schema), evidence verification, cache
internal/cards/      the deck model = the contract with Claude (cards.Schema)
internal/session/    decisions → report sections, Markdown rendering
internal/tui/        Bubble Tea v2 UI: map, cards, reasons, summary
```

Changing the prompt: `internal/analyze/prompt.go`; bump `PromptVersion` to invalidate caches.

Trying the UI on a real deck without a terminal:

```bash
tlar analyze -C path/to/repo --pr 42 > /tmp/deck.json
TLAR_DECK=/tmp/deck.json TLAR_REPO=path/to/repo TLAR_SHOW=card1 go test ./internal/tui -run Smoke -v
# TLAR_SHOW: map | card1 | card1x | tags | note | summary | report
```

The product description and design decisions (in Polish) are in
[docs/PRODUCT.md](docs/PRODUCT.md).
