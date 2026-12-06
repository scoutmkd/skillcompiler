package learning

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Aspect is the side of a skill a level describes. Knowing how something works
// (concept) is not the same as being able to do it (practice), so evidence is
// kept and judged separately for each.
type Aspect string

// The two aspects.
const (
	Concept  Aspect = "concept"
	Practice Aspect = "practice"
)

// Aspects lists both aspects in the order they are shown.
var Aspects = []Aspect{Concept, Practice}

// Valid reports whether a is a defined aspect.
func (a Aspect) Valid() bool { return a == Concept || a == Practice }

// EvidenceKind says what an evidence record is a fact about.
type EvidenceKind string

// The kinds. Only SelfReport and Completion come from the developer. Pass, Fail
// and Mixed are results of an assessment and are written by code, never by a
// model's opinion. A Retraction cancels one earlier record and keeps it on file.
const (
	SelfReport EvidenceKind = "self_report"
	Pass       EvidenceKind = "pass"
	Fail       EvidenceKind = "fail"
	Mixed      EvidenceKind = "mixed"
	Completion EvidenceKind = "completion"
	Retraction EvidenceKind = "retraction"
)

// Evidence is one append-only fact about a profile's skill. Records are never
// edited or deleted; a mistake is corrected by a Retraction.
type Evidence struct {
	ID       int64 // assigned in the order records were appended; defines "earlier"
	Profile  int64
	Skill    taxonomy.ID
	Name     string
	Aspect   Aspect
	Kind     EvidenceKind
	Level    Level
	Ref      string // probe set for an assessment, step for a completion
	Goal     int64  // the goal being worked on, when relevant
	Retracts int64  // for a Retraction: the ID it cancels
	Note     string
	At       time.Time
}

// ErrInvalidEvidence means a record breaks the rules for its kind.
var ErrInvalidEvidence = errors.New("invalid evidence")

// MaxNoteRunes bounds the free-text note on a record.
const MaxNoteRunes = 300

// Validate checks a record before it is appended.
func (e Evidence) Validate() error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidEvidence, fmt.Sprintf(format, args...))
	}
	if strings.TrimSpace(string(e.Skill)) == "" {
		return bad("no skill")
	}
	if !e.Aspect.Valid() {
		return bad("unknown aspect %q", e.Aspect)
	}
	if len([]rune(e.Note)) > MaxNoteRunes {
		return bad("note too long")
	}
	switch e.Kind {
	case SelfReport:
		if !e.Level.Valid() {
			return bad("level out of range")
		}
	case Pass, Fail, Mixed, Completion:
		if e.Level < LevelAware || e.Level > LevelProficient {
			return bad("%s needs a level from 1 to 3", e.Kind)
		}
		if e.Kind != Completion && strings.TrimSpace(e.Ref) == "" {
			return bad("%s needs the probe set it came from, or a repeat could not be recognised", e.Kind)
		}
	case Retraction:
		if e.Retracts <= 0 {
			return bad("a retraction must name the record it cancels")
		}
	default:
		return bad("unknown kind %q", e.Kind)
	}
	return nil
}

// Key identifies the facts a record belongs to.
type Key struct {
	Skill  taxonomy.ID
	Aspect Aspect
}

// AspectState is what the evidence for one skill aspect adds up to. It keeps
// the facts apart: claiming a level, passing a check and finishing a learning
// activity each leave their own trace.
type AspectState struct {
	Claimed   Level // the developer's latest self-report
	Supported Level // highest level a passed check supports
	Completed Level // highest level of learning the developer says they finished

	failOpen  [LevelProficient + 1]bool  // failed checks not yet answered by a pass
	failDone  [LevelProficient + 1]Level // highest completion since that failure
	mixedOpen [LevelProficient + 1]bool  // inconclusive checks not yet answered
	attempted map[string]bool            // assessment refs that already counted

	// Repeats counts assessments ignored because their probe set was already used.
	Repeats int
}

// BestKnown is the highest level any fact points to. It only sets where learning
// starts; it is never shown as proficiency.
func (s AspectState) BestKnown() Level { return max(s.Supported, s.Completed, s.Claimed) }

// LowestFail returns the lowest open failed level at or below upTo.
func (s AspectState) LowestFail(upTo Level) (Level, bool) {
	for l := LevelAware; l <= min(upTo, LevelProficient); l++ {
		if s.failOpen[l] {
			return l, true
		}
	}
	return 0, false
}

// OpenFails lists every open failed level, lowest first.
func (s AspectState) OpenFails() []Level {
	var out []Level
	for l := LevelAware; l <= LevelProficient; l++ {
		if s.failOpen[l] {
			out = append(out, l)
		}
	}
	return out
}

// FirstInconclusive returns the lowest open inconclusive level at or below upTo.
func (s AspectState) FirstInconclusive(upTo Level) (Level, bool) {
	for l := LevelAware; l <= min(upTo, LevelProficient); l++ {
		if s.mixedOpen[l] {
			return l, true
		}
	}
	return 0, false
}

// OpenInconclusive lists every open inconclusive level, lowest first.
func (s AspectState) OpenInconclusive() []Level {
	var out []Level
	for l := LevelAware; l <= LevelProficient; l++ {
		if s.mixedOpen[l] {
			out = append(out, l)
		}
	}
	return out
}

// recheckDone reports whether every open failure at or below target has been
// followed by completed learning that reaches target.
func (s AspectState) recheckDone(target Level) bool {
	found := false
	for l := LevelAware; l <= min(target, LevelProficient); l++ {
		if !s.failOpen[l] {
			continue
		}
		found = true
		if s.failDone[l] < target {
			return false
		}
	}
	return found
}

// apply folds one record in. The rules are the table in docs/DESIGN.md.
func (s *AspectState) apply(e Evidence) {
	isCheck := e.Kind == Pass || e.Kind == Fail || e.Kind == Mixed
	if isCheck && e.Ref != "" {
		if s.attempted[e.Ref] {
			s.Repeats++ // recorded in the log, but a repeat of a used probe set does not count
			return
		}
		if s.attempted == nil {
			s.attempted = map[string]bool{}
		}
		s.attempted[e.Ref] = true
	}

	switch e.Kind {
	case SelfReport:
		s.Claimed = e.Level
	case Pass:
		// A pass supports its own level and nothing above it.
		s.Supported = max(s.Supported, e.Level)
		for l := LevelAware; l <= e.Level; l++ {
			s.failOpen[l], s.failDone[l], s.mixedOpen[l] = false, 0, false
		}
	case Fail:
		// A failure never removes an earlier pass: both stay visible.
		s.failOpen[e.Level], s.failDone[e.Level] = true, 0
	case Mixed:
		s.mixedOpen[e.Level] = true
	case Completion:
		// Completed learning is not an assessment: it never raises Supported.
		s.Completed = max(s.Completed, e.Level)
		for l := LevelAware; l <= LevelProficient; l++ {
			if s.failOpen[l] {
				s.failDone[l] = max(s.failDone[l], e.Level)
			}
		}
	case Retraction:
		// Handled by Fold, which drops the cancelled record before it gets here.
	}
}

// RetractedIDs returns the IDs that a retraction in records cancels.
func RetractedIDs(records []Evidence) map[int64]bool {
	out := map[int64]bool{}
	for _, e := range records {
		if e.Kind == Retraction {
			out[e.Retracts] = true
		}
	}
	return out
}

// Competency is the folded evidence of one profile.
type Competency map[Key]AspectState

// State returns the state of one skill aspect; the zero value means no evidence.
func (c Competency) State(skill taxonomy.ID, aspect Aspect) AspectState {
	return c[Key{skill, aspect}]
}

// Fold turns a profile's evidence into a Competency.
//
// Records are applied in ID order whatever order they arrive in, and records
// cancelled by a retraction are skipped. Evidence for different skills and
// aspects never mixes.
func Fold(records []Evidence) Competency {
	ordered := slices.Clone(records)
	slices.SortStableFunc(ordered, func(a, b Evidence) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		default:
			return 0
		}
	})

	retracted := RetractedIDs(ordered)

	states := Competency{}
	for _, e := range ordered {
		if e.Kind == Retraction || retracted[e.ID] || e.Validate() != nil {
			continue
		}
		key := Key{e.Skill, e.Aspect}
		st := states[key]
		st.apply(e)
		states[key] = st
	}
	return states
}
