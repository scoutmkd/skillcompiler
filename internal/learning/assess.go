package learning

import (
	"fmt"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Status is how one aspect of one requirement stands, by the first matching
// rule in docs/DESIGN.md.
type Status string

// The statuses shown to the developer.
const (
	StatusSupported    Status = "supported"        // a passed check covers the target
	StatusConflicting  Status = "conflicting"      // a failed check contradicts a passed one
	StatusRecheck      Status = "awaiting_recheck" // failed, then learning completed: check again
	StatusGap          Status = "gap"              // a failed check shows a gap
	StatusInconclusive Status = "inconclusive"     // a check could not decide
	StatusCompleted    Status = "completed"        // learning finished, nothing assessed
	StatusSelfReported Status = "self_reported"    // claimed, nothing assessed
	StatusTransferable Status = "transferable"     // related knowledge shortens the path
	StatusPartial      Status = "partial"          // some level is known, below the target
	StatusMissing      Status = "missing"          // nothing known
	StatusNoTarget     Status = "no_target"        // the requirement sets no level here
	StatusExcluded     Status = "excluded"         // marked not required
	StatusUndecided    Status = "undecided"        // importance still unconfirmed
)

// Action says what the path does about an aspect.
type Action string

// The actions.
const (
	ActionNone   Action = "none"
	ActionVerify Action = "verify" // needs an assessment, not learning
	ActionLearn  Action = "learn"
)

// Credit is knowledge of a related skill that shortens learning. It is never
// assessed proficiency in the target skill.
type Credit struct {
	Level Level
	From  taxonomy.ID
	Name  string
	Basis string // "assessed", "completed" or "self-reported"
	Why   string
}

// Verdict is the outcome of judging one aspect against a target level.
type Verdict struct {
	Target Level
	Status Status
	Action Action
	From   Level  // where learning starts, for ActionLearn
	Code   string // stable reason code, for tests and diffs
	Why    string // a sentence built from a template, never from a model
	Credit Credit // set when Status is StatusTransferable
}

// Assess judges one aspect against target. mustHave decides whether an
// unverified claim or completion needs a verification step. credit is the best
// transferable knowledge, or the zero Credit.
//
// The rules and their order are the table in docs/DESIGN.md. When facts
// disagree the result is the more cautious one and the contradiction is named.
func Assess(st AspectState, target Level, mustHave bool, credit Credit) Verdict {
	v := Verdict{Target: target, Action: ActionNone}
	lowest, failed := st.LowestFail(target)
	verifyIf := func(cond bool) Action {
		if cond {
			return ActionVerify
		}
		return ActionNone
	}

	switch {
	case failed && st.recheckDone(target):
		v.Status, v.Action, v.Code = StatusRecheck, ActionVerify, "RECHECK"
		v.Why = fmt.Sprintf("A check at level %d failed and you have completed learning since. A new check will settle it.", lowest)
	case failed && st.Supported >= lowest:
		v.Status, v.Action, v.Code = StatusConflicting, ActionVerify, "CONFLICT"
		v.Why = fmt.Sprintf("An earlier check supported level %d, but a later check at level %d failed. Both stay on record; a new check will settle it.", st.Supported, lowest)
	case failed:
		v.Status, v.Action, v.Code = StatusGap, ActionLearn, "FAILED_CHECK"
		v.From = min(lowest-1, st.BestKnown())
		v.Why = fmt.Sprintf("A check at level %d failed, so learning restarts from level %d.", lowest, v.From)
	case st.Supported >= target:
		v.Status, v.Code = StatusSupported, "SUPPORTED"
		v.Why = fmt.Sprintf("A passed check supports level %d; level %d is needed.", st.Supported, target)
	default:
		return assessUnsupported(st, target, mustHave, credit, v, verifyIf)
	}
	return v
}

// assessUnsupported handles the cases where no passed check covers the target.
func assessUnsupported(st AspectState, target Level, mustHave bool, credit Credit, v Verdict, verifyIf func(bool) Action) Verdict {
	switch mixed, inconclusive := st.FirstInconclusive(target); {
	case inconclusive && (st.Claimed >= target || st.Completed >= target):
		v.Status, v.Action, v.Code = StatusInconclusive, ActionVerify, "INCONCLUSIVE_VERIFY"
		v.Why = fmt.Sprintf("A check at level %d was inconclusive. A new check can settle it.", mixed)
	case inconclusive:
		v.Status, v.Action, v.Code = StatusInconclusive, ActionLearn, "INCONCLUSIVE_LEARN"
		v.From = st.BestKnown()
		v.Why = fmt.Sprintf("A check at level %d was inconclusive and nothing you reported reaches level %d, so learning continues from level %d.", mixed, target, v.From)
	case st.Completed >= target:
		v.Status, v.Action, v.Code = StatusCompleted, verifyIf(mustHave), "COMPLETED_UNASSESSED"
		v.Why = fmt.Sprintf("You completed learning to level %d. Completing learning is not an assessment, so this is not yet supported.", st.Completed)
	case st.Claimed >= target:
		v.Status, v.Action, v.Code = StatusSelfReported, verifyIf(mustHave), "SELF_REPORTED"
		v.Why = fmt.Sprintf("You reported level %d. Nothing has checked it yet.", st.Claimed)
	default:
		v.From = st.BestKnown()
		v.Action = ActionLearn
		switch {
		case credit.Level > v.From:
			v.Status, v.Code, v.Credit = StatusTransferable, "TRANSFERABLE", credit
			v.From = credit.Level
			v.Why = fmt.Sprintf("Your %s knowledge of %s transfers up to level %d. That is a starting point, not proof.", credit.Basis, credit.Name, credit.Level)
		case v.From > 0:
			v.Status, v.Code = StatusPartial, "PARTIAL"
			v.Why = fmt.Sprintf("The most you have shown is level %d; level %d is needed.", v.From, target)
		default:
			v.Status, v.Code = StatusMissing, "MISSING"
			v.Why = fmt.Sprintf("Nothing in your profile reaches level 1; level %d is needed.", target)
		}
	}
	return v
}

// AttentionRank orders statuses from most to least in need of attention. It is
// used to summarise a requirement by its weakest aspect.
func (s Status) AttentionRank() int {
	switch s {
	case StatusMissing:
		return 0
	case StatusPartial:
		return 1
	case StatusTransferable:
		return 2
	case StatusGap:
		return 3
	case StatusConflicting:
		return 4
	case StatusInconclusive:
		return 5
	case StatusRecheck:
		return 6
	case StatusCompleted:
		return 7
	case StatusSelfReported:
		return 8
	case StatusSupported, StatusNoTarget, StatusExcluded, StatusUndecided:
		return 9
	default:
		return 9
	}
}

var statusLabels = map[Status]string{
	StatusSupported:    "Supported by assessment",
	StatusConflicting:  "Conflicting evidence",
	StatusRecheck:      "Awaiting re-check",
	StatusGap:          "Gap shown by a check",
	StatusInconclusive: "Inconclusive check",
	StatusCompleted:    "Learning completed, not assessed",
	StatusSelfReported: "Self-reported, not assessed",
	StatusTransferable: "Related knowledge, needs learning",
	StatusPartial:      "Partly known",
	StatusMissing:      "Missing",
	StatusNoTarget:     "No level required",
	StatusExcluded:     "Not required",
	StatusUndecided:    "Unconfirmed",
}

// Label is the wording shown to the developer.
func (s Status) Label() string { return statusLabels[s] }
