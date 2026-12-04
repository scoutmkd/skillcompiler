package taxonomy

import (
	"cmp"
	"regexp"
	"slices"
	"unicode"
	"unicode/utf8"
)

type term struct {
	skill ID
	name  string
	re    *regexp.Regexp
}

func newTerm(id ID, name string, caseSensitive bool) term {
	pattern := regexp.QuoteMeta(name)
	if !caseSensitive {
		pattern = "(?i)" + pattern
	}
	return term{skill: id, name: name, re: regexp.MustCompile(pattern)}
}

// sortTerms puts longer names first so "REST API" wins over "API".
func sortTerms(terms []term) {
	slices.SortFunc(terms, func(a, b term) int {
		return cmp.Or(cmp.Compare(len(b.name), len(a.name)), cmp.Compare(a.name, b.name))
	})
}

// Mention is a place in a text where a skill is named. Start and End are byte
// offsets into that text.
type Mention struct {
	Skill      Skill
	Start, End int
}

// Mentions finds whole-word skill names in text, in order of appearance. It
// does not understand meaning: "Python is not required" still mentions Python.
func (t *Taxonomy) Mentions(text string) []Mention {
	var found []Mention
	taken := make([]bool, len(text))
	for _, tm := range t.terms {
		for _, loc := range tm.re.FindAllStringIndex(text, -1) {
			start, end := loc[0], loc[1]
			if !wordBoundary(text, start, end) || slices.Contains(taken[start:end], true) {
				continue
			}
			for i := start; i < end; i++ {
				taken[i] = true
			}
			found = append(found, Mention{Skill: t.byID[tm.skill], Start: start, End: end})
		}
	}
	slices.SortFunc(found, func(a, b Mention) int { return cmp.Compare(a.Start, b.Start) })
	return found
}

// wordBoundary is stricter than regexp's \b, which mishandles C#, C++ and .NET.
func wordBoundary(text string, start, end int) bool {
	if start > 0 {
		if r, _ := utf8.DecodeLastRuneInString(text[:start]); isWordRune(r) {
			return false
		}
	}
	if end < len(text) {
		if r, _ := utf8.DecodeRuneInString(text[end:]); isWordRune(r) {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '+' || r == '#'
}
