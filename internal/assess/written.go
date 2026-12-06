package assess

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Limits on a written answer, in characters.
const (
	MinAnswerRunes = 40
	MaxAnswerRunes = 2000
	// A criterion is only judged met when the model quotes at least this much of
	// the answer as the reason: a one-word quote shows nothing.
	MinQuoteRunes = 10
	maxFeedback   = 600
)

// Criterion is one predetermined point of a rubric. The model never writes or
// changes it: it only says whether an answer meets it.
type Criterion struct {
	ID            string
	Understanding string // the technical understanding the criterion stands for
	Required      bool
	Satisfied     string // when the criterion counts as met
}

// WrittenSet is a curated written question with its rubric. Like a probe set it
// is versioned, belongs to one skill, aspect and level, and can count once.
type WrittenSet struct {
	ID       string
	Version  int
	Skill    taxonomy.ID
	Aspect   learning.Aspect
	Level    learning.Level
	Title    string
	Prompt   string
	Code     string // code to review, shown with the prompt; never run
	Criteria []Criterion
}

// Limitation says what this written assessment is and is not. A code-review
// question adds that a short snippet is a narrow sample of the skill.
func (w WrittenSet) Limitation() string {
	text := WrittenLimitation(w.Aspect)
	if w.Code != "" {
		text += " The code is only shown to you and is never run. Reviewing one short snippet is a narrow sample: it does not establish production-level expertise."
	}
	return text
}

// WrittenLimitation says what a written assessment is and is not.
func WrittenLimitation(aspect learning.Aspect) string {
	base := "This is a short written answer. An AI model reads it against a fixed rubric and says which points it meets and where in your answer it found them; " +
		"the program checks that reading and decides the result by a fixed rule. "
	if aspect == learning.Practice {
		return base + "It assesses how you would approach a realistic situation. It is not proof that you can write, run or operate production code, and no code of yours is run."
	}
	return base + "It assesses whether you can explain how something works. It does not show that you can build or run anything."
}

type rawCriterion struct {
	ID            string `json:"id"`
	Understanding string `json:"understanding"`
	Required      bool   `json:"required"`
	Satisfied     string `json:"satisfied"`
}

type rawWritten struct {
	ID       string         `json:"id"`
	Version  int            `json:"version"`
	Skill    string         `json:"skill"`
	Aspect   string         `json:"aspect"`
	Level    int            `json:"level"`
	Title    string         `json:"title"`
	Format   string         `json:"format"`
	Prompt   string         `json:"prompt"`
	Code     string         `json:"code"`
	Criteria []rawCriterion `json:"criteria"`
}

type rawRubricFile struct {
	Sets []rawWritten `json:"sets"`
}

// loadWritten reads every rubrics/*.json file of fsys into b. Having none is fine.
func (b *Bank) loadWritten(fsys fs.FS) error {
	names, err := fs.Glob(fsys, "rubrics/*.json")
	if err != nil {
		return err
	}
	slices.Sort(names)
	b.writtenByID = map[string]int{}
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		var f rawRubricFile
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for _, r := range f.Sets {
			set, err := convertWritten(r)
			if err != nil {
				return fmt.Errorf("%s: written set %q: %w", name, r.ID, err)
			}
			_, keyed := b.byID[set.ID]
			_, written := b.writtenByID[set.ID]
			if keyed || written {
				return fmt.Errorf("%s: duplicate assessment ID %q", name, set.ID)
			}
			b.writtenByID[set.ID] = len(b.written)
			b.written = append(b.written, set)
		}
	}
	slices.SortFunc(b.written, func(a, c WrittenSet) int { return strings.Compare(a.ID, c.ID) })
	for i, s := range b.written {
		b.writtenByID[s.ID] = i
	}
	return nil
}

func convertWritten(r rawWritten) (WrittenSet, error) {
	set := WrittenSet{
		ID: r.ID, Version: r.Version, Skill: taxonomy.ID(r.Skill), Aspect: learning.Aspect(r.Aspect),
		Level: learning.Level(r.Level), Title: r.Title, Prompt: r.Prompt, Code: r.Code,
	}
	switch {
	case strings.TrimSpace(set.ID) == "" || strings.ContainsAny(set.ID, " /"):
		return set, errors.New("a written set needs an ID without spaces or slashes")
	case set.Version < 1:
		return set, errors.New("version must be 1 or more")
	case !set.Aspect.Valid():
		return set, fmt.Errorf("unknown aspect %q", r.Aspect)
	case set.Level < learning.LevelAware || set.Level > learning.LevelProficient:
		return set, fmt.Errorf("level %d is outside 1 to 3", r.Level)
	case learning.Format(r.Format) != learning.FormatRubric:
		return set, fmt.Errorf("format %q is not rubric", r.Format)
	case strings.TrimSpace(set.Title) == "" || strings.TrimSpace(set.Prompt) == "" || set.Skill == "":
		return set, errors.New("a written set needs a title, a prompt and a skill")
	case len(r.Criteria) < 2 || len(r.Criteria) > 6:
		return set, fmt.Errorf("a rubric has 2 to 6 criteria, not %d", len(r.Criteria))
	}
	seen, required := map[string]bool{}, 0
	for _, rc := range r.Criteria {
		if strings.TrimSpace(rc.ID) == "" || seen[rc.ID] || !simpleID.MatchString(rc.ID) {
			return set, fmt.Errorf("criterion ID %q is missing, repeated or not a plain token", rc.ID)
		}
		seen[rc.ID] = true
		if strings.TrimSpace(rc.Understanding) == "" || strings.TrimSpace(rc.Satisfied) == "" {
			return set, fmt.Errorf("criterion %s needs the understanding it stands for and a satisfaction condition", rc.ID)
		}
		if rc.Required {
			required++
		}
		set.Criteria = append(set.Criteria, Criterion(rc))
	}
	if required == 0 {
		return set, errors.New("a rubric needs at least one required criterion")
	}
	return set, nil
}

var simpleID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,15}$`)

// Written returns a written set by ID.
func (b *Bank) Written(id string) (WrittenSet, bool) {
	i, ok := b.writtenByID[id]
	if !ok {
		return WrittenSet{}, false
	}
	return b.written[i], true
}

// AllWritten returns every written set, ordered by ID.
func (b *Bank) AllWritten() []WrittenSet { return slices.Clone(b.written) }

// WrittenFor returns the written sets for exactly this skill, aspect and level.
func (b *Bank) WrittenFor(skill taxonomy.ID, aspect learning.Aspect, level learning.Level) []WrittenSet {
	var out []WrittenSet
	for _, s := range b.written {
		if s.Skill == skill && s.Aspect == aspect && s.Level == level {
			out = append(out, s)
		}
	}
	return out
}

// ErrAnswerLength means a written answer is too short or too long to assess.
var ErrAnswerLength = errors.New("the answer length is out of range")

// CleanAnswer normalises line endings and surrounding space, and checks length.
func CleanAnswer(text string) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\x00", ""))
	switch n := utf8.RuneCountInString(text); {
	case n < MinAnswerRunes:
		return text, fmt.Errorf("%w: write at least %d characters", ErrAnswerLength, MinAnswerRunes)
	case n > MaxAnswerRunes:
		return text, fmt.Errorf("%w: write at most %d characters", ErrAnswerLength, MaxAnswerRunes)
	}
	return text, nil
}
