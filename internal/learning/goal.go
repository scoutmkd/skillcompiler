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

// Goal is an objective and the text that describes it.
type Goal struct {
	ID        int64
	Kind      GoalKind
	Title     string
	Text      string
	Source    Source
	Note      string // what happened during the last extraction
	CreatedAt time.Time
}
