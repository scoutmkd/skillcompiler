package learning

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Candidate is a requirement proposed by an extractor. Nothing in it is trusted.
type Candidate struct {
	SkillID    string `json:"skill_id"`
	Name       string `json:"name"`
	Concept    int    `json:"concept_level"`
	Practice   int    `json:"practice_level"`
	Importance string `json:"importance"`
	Origin     string `json:"origin"`
	Quote      string `json:"quote"`
	AltGroup   int    `json:"alt_group"`
}

// Catalogue is the part of the taxonomy that Build needs.
type Catalogue interface {
	Lookup(taxonomy.ID) (taxonomy.Skill, bool)
	Resolve(name string) (taxonomy.Skill, bool)
}

// ErrInvalidCandidate means the proposal breaks the contract, so none of it
// should be used.
var ErrInvalidCandidate = errors.New("invalid requirement proposal")

// Limits on what one extraction may add.
const (
	MaxRequirements = 20
	maxNameRunes    = 60
	minQuoteRunes   = 4
)

// Build validates candidates against the goal text and the catalogue.
//
// A contract breach rejects everything. A single unusable skill is dropped with
// a note. A quote that is not in the text is removed and the requirement is
// marked inferred. A found quote shows the words exist, not that they support
// the requirement: the user still reviews each one.
func Build(candidates []Candidate, source string, cat Catalogue) (reqs []Requirement, notes []string, err error) {
	text := normalise(source)
	index := map[taxonomy.ID]int{}

	for i, c := range candidates {
		r := Requirement{
			Concept:    Level(c.Concept),
			Practice:   Level(c.Practice),
			Importance: Importance(c.Importance),
			Origin:     Origin(c.Origin),
			AltGroup:   max(c.AltGroup, 0),
		}
		switch {
		case !r.Concept.Valid() || !r.Practice.Valid():
			return nil, nil, fmt.Errorf("%w: item %d: level out of range", ErrInvalidCandidate, i+1)
		case !r.Importance.Valid():
			return nil, nil, fmt.Errorf("%w: item %d: unknown importance", ErrInvalidCandidate, i+1)
		case r.Origin != Explicit && r.Origin != Inferred:
			return nil, nil, fmt.Errorf("%w: item %d: unknown origin", ErrInvalidCandidate, i+1)
		}

		skill, ok := resolveSkill(c, cat)
		if !ok {
			notes = append(notes, fmt.Sprintf("Skipped item %d: no usable skill name.", i+1))
			continue
		}
		r.Skill, r.Name = skill.ID, skill.Name

		quote := strings.TrimSpace(c.Quote)
		if utf8.RuneCountInString(quote) >= minQuoteRunes && strings.Contains(text, normalise(quote)) {
			r.Quote = quote
		} else {
			r.Origin = Inferred
		}

		if at, seen := index[r.Skill]; seen {
			reqs[at] = merge(reqs[at], r)
			continue
		}
		if len(reqs) == MaxRequirements {
			notes = append(notes, fmt.Sprintf("Only the first %d requirements were kept.", MaxRequirements))
			break
		}
		index[r.Skill] = len(reqs)
		reqs = append(reqs, r)
	}

	dropLoneGroups(reqs)
	return reqs, notes, nil
}

func resolveSkill(c Candidate, cat Catalogue) (taxonomy.Skill, bool) {
	if s, ok := cat.Lookup(taxonomy.ID(c.SkillID)); ok {
		return s, true
	}
	name := cleanName(c.Name)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return taxonomy.Skill{}, false
	}
	if s, ok := cat.Resolve(name); ok {
		return s, true
	}
	return taxonomy.CustomSkill(name)
}

// cleanName removes control characters and collapses spaces.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

var punctuation = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "–", "-", "—", "-")

// normalise makes quote matching ignore case, spacing and typographic quotes.
func normalise(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(punctuation.Replace(s))), " ")
}

// merge combines two proposals for the same skill without guessing: if one
// says "required" and the other "not required", a person has to decide.
func merge(a, b Requirement) Requirement {
	rank := map[Importance]int{Must: 3, Nice: 2, Unconfirmed: 1, NotRequired: 0}
	out := a
	switch {
	case (a.Importance == NotRequired) != (b.Importance == NotRequired):
		out.Importance, out.AltGroup = Unconfirmed, 0
	case rank[b.Importance] > rank[a.Importance]:
		out.Importance, out.AltGroup = b.Importance, b.AltGroup
	}
	out.Concept = max(a.Concept, b.Concept)
	out.Practice = max(a.Practice, b.Practice)
	if out.Quote == "" {
		out.Quote, out.Origin = b.Quote, b.Origin
	}
	return out
}

// dropLoneGroups clears groups that have only one member left.
func dropLoneGroups(reqs []Requirement) {
	members := map[int]int{}
	for _, r := range reqs {
		members[r.AltGroup]++
	}
	for i := range reqs {
		if members[reqs[i].AltGroup] < 2 {
			reqs[i].AltGroup = 0
		}
	}
}
