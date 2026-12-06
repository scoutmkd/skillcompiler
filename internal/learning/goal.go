package learning

import "time"

// GoalKind says what sort of objective the user described.
type GoalKind string

// The goal kinds offered in the interface.
const (
	KindJob       GoalKind = "job"
	KindProject   GoalKind = "project"
	KindStack     GoalKind = "stack"
	KindObjective GoalKind = "objective"
)

// Valid reports whether k is a defined kind.
func (k GoalKind) Valid() bool {
	switch k {
	case KindJob, KindProject, KindStack, KindObjective:
		return true
	default:
		return false
	}
}

// Source says how a goal's requirements were produced. It is shown to the user
// so that fallback results are never mistaken for model output.
type Source string

// SourceNone means extraction has not finished.
const (
	SourceNone     Source = "none"
	SourceLive     Source = "live"
	SourceFallback Source = "fallback"
)

// Goal is an objective and the text that describes it. It belongs to exactly
// one profile for its whole life.
type Goal struct {
	ID        int64
	ProfileID int64
	Kind      GoalKind
	Title     string
	Text      string
	Source    Source
	Note      string // what happened during the last extraction
	CreatedAt time.Time
	Deadline  string // optional preparation deadline, YYYY-MM-DD; empty for none

	// Revision counts changes to the requirements. The developer confirms one
	// revision at a time; any later change makes the confirmation out of date.
	Revision     int
	Confirmed    bool
	ConfirmedRev int
}

// NeedsConfirmation reports whether the requirements have never been confirmed
// or have changed since they were.
func (g Goal) NeedsConfirmation() bool { return !g.Confirmed || g.ConfirmedRev != g.Revision }

// Edited reports whether a confirmation exists but the requirements changed after it.
func (g Goal) Edited() bool { return g.Confirmed && g.ConfirmedRev != g.Revision }
