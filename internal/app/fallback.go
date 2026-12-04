package app

import (
	"strings"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// fallbackRequirements lists the skills the text names. Keyword matching cannot
// tell "required" from "not required", so every item is left unconfirmed for the
// user to judge, with the surrounding text to judge it by.
func fallbackRequirements(tax *taxonomy.Taxonomy, text string) []learning.Requirement {
	var reqs []learning.Requirement
	seen := map[taxonomy.ID]bool{}
	for _, m := range tax.Mentions(text) {
		if seen[m.Skill.ID] || len(reqs) == learning.MaxRequirements {
			continue
		}
		seen[m.Skill.ID] = true
		reqs = append(reqs, learning.Requirement{
			Skill:      m.Skill.ID,
			Name:       m.Skill.Name,
			Concept:    learning.LevelWorking, // a default, not a finding
			Practice:   learning.LevelWorking,
			Importance: learning.Unconfirmed,
			Origin:     learning.Explicit,
			Quote:      sentence(text, m.Start, m.End),
		})
	}
	return reqs
}

const quoteContext = 100 // bytes kept on each side of a long sentence

// sentence returns the sentence or line around text[start:end]. A full stop
// only ends a sentence when space follows, so "Node.js" stays whole.
func sentence(text string, start, end int) string {
	from := 0
	for _, sep := range []string{"\n", ". ", "! ", "? "} {
		if i := strings.LastIndex(text[:start], sep); i >= 0 {
			from = max(from, i+len(sep))
		}
	}
	to := len(text)
	for _, sep := range []string{"\n", ". ", "! ", "? "} {
		if i := strings.Index(text[end:], sep); i >= 0 {
			to = min(to, end+i+len(strings.TrimRight(sep, " \n")))
		}
	}
	// Trim long sentences at spaces, which cannot split a multi-byte character.
	if start-from > quoteContext {
		if i := strings.IndexByte(text[start-quoteContext:start], ' '); i >= 0 {
			from = start - quoteContext + i + 1
		}
	}
	if to-end > quoteContext {
		if i := strings.LastIndexByte(text[end:end+quoteContext], ' '); i >= 0 {
			to = end + i
		}
	}
	return strings.TrimSpace(text[from:to])
}
