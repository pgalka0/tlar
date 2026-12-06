package analyze

import (
	"fmt"
	"sort"
	"strings"
)

// PromptVersion is part of the cache key: bump it when the prompt changes meaningfully.
const PromptVersion = "4"

const maxInlineDiff = 350_000

type promptInput struct {
	Language     string
	Base, Head   string
	Branch       string
	PR           int
	Scope        string
	ChangedLines map[string]int
	DocFiles     []string
	Diff         string
	Pathspecs    []string
}

func buildPrompt(in promptInput) string {
	var b strings.Builder
	b.WriteString(`You are the analysis engine of TLAR (Tinder Like Agent Reviewer).

A human reviewer will spend only a few minutes on this pull request in a terminal. They will see
a deck of cards and swipe each one: like or dislike. Your job is to build that deck so they can
judge whether the ARCHITECTURE goes in the right direction, without reading the whole diff.
Correctness bugs are another agent's job; focus on design: concepts, layers, boundaries,
dependencies, contracts, patterns, naming of concepts.

The team's taste lives in its documentation. Judge every concept against the docs first.

## What to do

1. Understand the change. Read the diff below; read full files when you need context.
2. Extract CONCEPTS: architecturally meaningful units (a new worker, service, repository,
   endpoint, domain model, integration, migration/schema change, new dependency between modules,
   new module, configuration knob, UI component...). A card is a concept, not a file. Fold tests
   into the concept they test; make a separate test_strategy card only if the testing approach
   itself is notable. Group several analogous concepts (e.g. 5 similar endpoints, a field threaded
   through 6 layers) into ONE card and list them in "members".
3. For each concept find the rules that govern it. Read the CLAUDE.md files in the directories of
   the changed files and their parents, relevant rules, skills, ADRs and reference pages. Then pick
   the mode:
   - "rule": the docs contain a rule about this. verdict = conforms | deviates.
   - "inferred_pattern": no written rule, but existing code shows a clear pattern (look at sibling
     code: other repositories, other workers...). Say e.g. "11 of 12 workers do X; this does Y".
     verdict = conforms | deviates.
   - "new_ground": no rule and no pattern; this change sets a precedent. verdict = unclear.
   - "contradiction": docs say one thing, existing code (not only this PR) does another.
4. "sources": for rule/contradiction quote the docs VERBATIM (one short sentence, copied exactly)
   with the doc path. For inferred_pattern cite 1-3 example files of the pattern, with a short
   verbatim line from each as the quote. Never invent a rule.
5. "heart": the 5-20 lines that are the essence of the concept, in the CURRENT version of the
   file (the files on disk are the reviewed commit). Keep it tight: centre it on the lines this
   PR added or changed, not on unrelated surrounding code. Use exact 1-based line numbers as the Read
   tool shows them. "anchor" must be a 10-60 character substring copied EXACTLY from one line
   inside the range — TLAR uses it to verify the location.
6. "call_sites": up to 3 places where the concept is wired or used (route registration, the
   caller, DI, scheduler...). Same location rules; a call site may be in an unchanged file.
   "label" says in a few words what happens there.
7. "members": for grouped cards, one location per member (heart-sized range, label = name).
8. "files": the exact changed-file paths (from the list below) that this card covers. Every
   changed file should belong to a card or be listed in "skipped" with a reason (e.g. lockfile,
   generated code, trivial docs edit).
9. "priority" 1-5: 5 = must see (deviation from a rule, contradiction, new ground with real
   consequences, new cross-module dependency); 1 = routine and conforming.
10. "suggested_tags": 2-3 short, specific reasons why a reviewer might dislike THIS card.
11. "id": stable slug "<kind>:<main-identifier>", e.g. "repository:invoice_repo".
12. "summary": 1-3 sentences: what it is and how it fits. "assessment": 1-3 sentences: how it
    compares with the rule/pattern and why that matters. Be concrete and honest; do not praise.
13. "map": an overview card shown first: the shape of the whole change in 3-8 short lines, with
    counts and relations, e.g. "3 new repositories: 2 per entity, 1 (X) joins two entities".
14. Return cards ordered by priority, highest first.

You are read-only: never modify files. `)
	fmt.Fprintf(&b, "Write all human-readable text (titles, summaries, assessments, map, tags, labels) in language: %s. Keep code identifiers as they are.\n\n", in.Language)

	b.WriteString("## The change\n\n")
	if in.PR > 0 {
		fmt.Fprintf(&b, "- Pull request: #%d\n", in.PR)
	}
	fmt.Fprintf(&b, "- Branch: %s\n- Base (merge base): %s\n- Reviewed commit: %s\n- Scope: %s\n\n", in.Branch, in.Base, in.Head, in.Scope)

	b.WriteString("### Changed files in scope (added+deleted lines)\n\n")
	files := make([]string, 0, len(in.ChangedLines))
	for f := range in.ChangedLines {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		fmt.Fprintf(&b, "- %s (%d)\n", f, in.ChangedLines[f])
	}

	b.WriteString("\n### Team documentation (read what is relevant)\n\n")
	for _, d := range in.DocFiles {
		fmt.Fprintf(&b, "- %s\n", d)
	}

	b.WriteString("\n### Diff\n\n")
	if len(in.Diff) > maxInlineDiff {
		fmt.Fprintf(&b, "The diff is too large to include. Get it per file with:\n`git diff %s %s -- <path>`\n", in.Base, in.Head)
	} else {
		b.WriteString("```diff\n")
		b.WriteString(in.Diff)
		b.WriteString("\n```\n")
	}
	return b.String()
}
