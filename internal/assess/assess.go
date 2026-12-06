// Package assess holds the curated assessments: multiple-choice probe sets
// with a stored answer key, and the scoring of submitted answers. It is pure:
// it reads no clock, runs no user code and never asks a model anything.
package assess

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

//go:embed bank/*.json rubrics/*.json
var bankFiles embed.FS

// Option is one answer choice. Its ID is a letter, a to d.
type Option struct {
	ID   string
	Text string
}

// Question is one curated question with its key. The key never leaves this
// package before an answer has been submitted: pages are built from QuestionView.
type Question struct {
	ID      string
	Kind    string // "concept" or "scenario"
	Prompt  string
	Options []Option
	Correct string
	Why     string
}

// ProbeSet is a fixed, versioned set of questions about one skill, aspect and
// level. Its ID is the probe-set identity recorded with the evidence: taking the
// same set again is a repeat and does not count again.
type ProbeSet struct {
	ID        string
	Version   int
	Skill     taxonomy.ID
	Aspect    learning.Aspect
	Level     learning.Level
	Title     string
	Format    learning.Format
	Questions []Question
}

// QuestionView is a question as shown before submission: no key, no explanation.
type QuestionView struct {
	ID      string
	Prompt  string
	Options []Option
}

// Views returns the questions without their keys.
func (p ProbeSet) Views() []QuestionView {
	out := make([]QuestionView, len(p.Questions))
	for i, q := range p.Questions {
		out[i] = QuestionView{ID: q.ID, Prompt: q.Prompt, Options: slices.Clone(q.Options)}
	}
	return out
}

// Errors reported for a submission that cannot be scored. They describe the
// submission, never the developer: nothing is recorded for them.
var (
	ErrUnanswered = errors.New("a question was not answered")
	ErrBadAnswer  = errors.New("an answer does not belong to this probe set")
)

// Item is the result for one question.
type Item struct {
	Question Question
	Chosen   string
	Right    bool
}

// Result is a scored submission.
type Result struct {
	Correct int
	Total   int
	Items   []Item
	Answers []learning.Answer
}

// Score checks submitted answers (question ID to option ID) against the key.
// Every question must be answered exactly once with one of its own options, and
// nothing else may be submitted; otherwise nothing is scored.
func Score(set ProbeSet, submitted map[string]string) (Result, error) {
	for id := range submitted {
		if !slices.ContainsFunc(set.Questions, func(q Question) bool { return q.ID == id }) {
			return Result{}, fmt.Errorf("%w: question %q", ErrBadAnswer, id)
		}
	}
	res := Result{Total: len(set.Questions)}
	for _, q := range set.Questions {
		chosen, ok := submitted[q.ID]
		if !ok || chosen == "" {
			return Result{}, fmt.Errorf("%w: %s", ErrUnanswered, q.ID)
		}
		if !slices.ContainsFunc(q.Options, func(o Option) bool { return o.ID == chosen }) {
			return Result{}, fmt.Errorf("%w: option %q of %s", ErrBadAnswer, chosen, q.ID)
		}
		right := chosen == q.Correct
		if right {
			res.Correct++
		}
		res.Items = append(res.Items, Item{Question: q, Chosen: chosen, Right: right})
		res.Answers = append(res.Answers, learning.Answer{Question: q.ID, Option: chosen})
	}
	return res, nil
}

// Bank is the set of probe sets available.
type Bank struct {
	sets []ProbeSet
	byID map[string]int

	written     []WrittenSet
	writtenByID map[string]int
}

type rawQuestion struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Prompt  string   `json:"prompt"`
	Options []string `json:"options"`
	Correct string   `json:"correct"`
	Why     string   `json:"why"`
}

type rawSet struct {
	ID        string        `json:"id"`
	Version   int           `json:"version"`
	Skill     string        `json:"skill"`
	Aspect    string        `json:"aspect"`
	Level     int           `json:"level"`
	Title     string        `json:"title"`
	Format    string        `json:"format"`
	Questions []rawQuestion `json:"questions"`
}

type rawFile struct {
	Sets []rawSet `json:"sets"`
}

// Load reads every bank/*.json file of fsys and validates the structure.
func Load(fsys fs.FS) (*Bank, error) {
	names, err := fs.Glob(fsys, "bank/*.json")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	b := &Bank{byID: map[string]int{}}
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		var f rawFile
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, r := range f.Sets {
			set, err := convert(r)
			if err != nil {
				return nil, fmt.Errorf("%s: set %q: %w", name, r.ID, err)
			}
			if _, dup := b.byID[set.ID]; dup {
				return nil, fmt.Errorf("%s: duplicate probe set %q", name, set.ID)
			}
			b.byID[set.ID] = len(b.sets)
			b.sets = append(b.sets, set)
		}
	}
	slices.SortFunc(b.sets, func(a, c ProbeSet) int { return strings.Compare(a.ID, c.ID) })
	for i, s := range b.sets {
		b.byID[s.ID] = i
	}
	if err := b.loadWritten(fsys); err != nil {
		return nil, err
	}
	return b, nil
}

// optionIDs are the letters given to a question's options, in order.
const optionIDs = "abcd"

func convert(r rawSet) (ProbeSet, error) {
	set := ProbeSet{
		ID: r.ID, Version: r.Version, Skill: taxonomy.ID(r.Skill), Aspect: learning.Aspect(r.Aspect),
		Level: learning.Level(r.Level), Title: r.Title, Format: learning.Format(r.Format),
	}
	switch {
	case strings.TrimSpace(set.ID) == "" || strings.ContainsAny(set.ID, " /"):
		return set, errors.New("a probe set needs an ID without spaces or slashes")
	case set.Version < 1:
		return set, errors.New("version must be 1 or more")
	case !set.Aspect.Valid():
		return set, fmt.Errorf("unknown aspect %q", r.Aspect)
	case set.Level < learning.LevelAware || set.Level > learning.LevelProficient:
		return set, fmt.Errorf("level %d is outside 1 to 3", r.Level)
	case set.Format != learning.FormatKeyed:
		return set, fmt.Errorf("format %q is not keyed", r.Format)
	case len(r.Questions) != learning.KeyedQuestions:
		return set, fmt.Errorf("a keyed set has exactly %d questions, not %d", learning.KeyedQuestions, len(r.Questions))
	case strings.TrimSpace(set.Title) == "" || set.Skill == "":
		return set, errors.New("a probe set needs a title and a skill")
	}
	seen := map[string]bool{}
	for _, rq := range r.Questions {
		q := Question{ID: rq.ID, Kind: rq.Kind, Prompt: rq.Prompt, Correct: rq.Correct, Why: rq.Why}
		if seen[q.ID] || strings.TrimSpace(q.ID) == "" {
			return set, fmt.Errorf("question ID %q is missing or repeated", q.ID)
		}
		seen[q.ID] = true
		if strings.TrimSpace(q.Prompt) == "" || strings.TrimSpace(q.Why) == "" {
			return set, fmt.Errorf("%s needs a prompt and an explanation", q.ID)
		}
		if q.Kind != "concept" && q.Kind != "scenario" {
			return set, fmt.Errorf("%s: kind %q is neither concept nor scenario", q.ID, q.Kind)
		}
		if (set.Aspect == learning.Practice) != (q.Kind == "scenario") {
			return set, fmt.Errorf("%s: a %s set takes %s questions", q.ID, set.Aspect, map[bool]string{true: "scenario", false: "concept"}[set.Aspect == learning.Practice])
		}
		if len(rq.Options) != len(optionIDs) {
			return set, fmt.Errorf("%s needs exactly %d options", q.ID, len(optionIDs))
		}
		texts := map[string]bool{}
		for i, text := range rq.Options {
			if strings.TrimSpace(text) == "" || texts[text] {
				return set, fmt.Errorf("%s: option %d is empty or repeated", q.ID, i+1)
			}
			texts[text] = true
			q.Options = append(q.Options, Option{ID: string(optionIDs[i]), Text: text})
		}
		if !slices.ContainsFunc(q.Options, func(o Option) bool { return o.ID == q.Correct }) {
			return set, fmt.Errorf("%s: the key %q is not one of the options", q.ID, q.Correct)
		}
		set.Questions = append(set.Questions, q)
	}
	return set, nil
}

var defaultBank = sync.OnceValue(func() *Bank {
	b, err := Load(bankFiles)
	if err != nil {
		// The bank is compiled into the program and checked by its tests, so this
		// is a build defect, like an invalid regular expression.
		panic("assess: invalid built-in bank: " + err.Error())
	}
	return b
})

// Default returns the built-in bank.
func Default() *Bank { return defaultBank() }

// Set returns a probe set by ID.
func (b *Bank) Set(id string) (ProbeSet, bool) {
	i, ok := b.byID[id]
	if !ok {
		return ProbeSet{}, false
	}
	return b.sets[i], true
}

// All returns every probe set, ordered by ID.
func (b *Bank) All() []ProbeSet { return slices.Clone(b.sets) }

// For returns the probe sets for exactly this skill, aspect and level, ordered
// by ID. A set for a lower level does not stand in for a higher one.
func (b *Bank) For(skill taxonomy.ID, aspect learning.Aspect, level learning.Level) []ProbeSet {
	var out []ProbeSet
	for _, s := range b.sets {
		if s.Skill == skill && s.Aspect == aspect && s.Level == level {
			out = append(out, s)
		}
	}
	return out
}

// Known lets the bank be checked against the skill graph.
type Known interface {
	Lookup(taxonomy.ID) (taxonomy.Skill, bool)
}

// Validate checks that every probe set names a skill the graph knows.
func (b *Bank) Validate(g Known) error {
	var errs []error
	for _, s := range b.sets {
		if _, ok := g.Lookup(s.Skill); !ok {
			errs = append(errs, fmt.Errorf("probe set %s: unknown skill %s", s.ID, s.Skill))
		}
	}
	for _, s := range b.written {
		if _, ok := g.Lookup(s.Skill); !ok {
			errs = append(errs, fmt.Errorf("written set %s: unknown skill %s", s.ID, s.Skill))
		}
	}
	return errors.Join(errs...)
}

// Cover counts the probe sets for one skill, aspect and level.
type Cover struct {
	Skill  taxonomy.ID
	Aspect learning.Aspect
	Level  learning.Level
	Sets   int
}

// Coverage lists what the bank covers, ordered by skill, aspect and level.
func (b *Bank) Coverage() []Cover {
	counts := map[Cover]int{}
	for _, s := range b.sets {
		counts[Cover{Skill: s.Skill, Aspect: s.Aspect, Level: s.Level}]++
	}
	out := make([]Cover, 0, len(counts))
	for c, n := range counts {
		c.Sets = n
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, c Cover) int {
		return cmpCover(a, c)
	})
	return out
}

func cmpCover(a, c Cover) int {
	if x := strings.Compare(string(a.Skill), string(c.Skill)); x != 0 {
		return x
	}
	if x := strings.Compare(string(a.Aspect), string(c.Aspect)); x != 0 {
		return x
	}
	return int(a.Level) - int(c.Level)
}
