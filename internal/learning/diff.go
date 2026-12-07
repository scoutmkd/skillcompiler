package learning

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// ChangeKind says how a path differs from the one before it.
type ChangeKind string

// The kinds of change.
const (
	ChangeAdded     ChangeKind = "added"
	ChangeRemoved   ChangeKind = "removed"
	ChangeChanged   ChangeKind = "changed"   // same step, different start, target, estimate, priority or prerequisites
	ChangePreserved ChangeKind = "preserved" // completed work that stays on record
)

// Change is one difference between two paths and the reason for it. Code is
// stable for tests; Text is a template filled from the facts, never model text.
type Change struct {
	Kind       ChangeKind `json:"kind"`
	StepID     string     `json:"step_id"`
	Name       string     `json:"name"`
	Aspect     Aspect     `json:"aspect"`
	Code       string     `json:"code"`
	Text       string     `json:"text"`
	OldMinutes int        `json:"old_minutes,omitempty"`
	NewMinutes int        `json:"new_minutes,omitempty"`
}

// CompletionRef is the reference stored with a completion record: the step and
// the path it was completed in.
func CompletionRef(stepID string, seq int) string { return fmt.Sprintf("%s@%d", stepID, seq) }

// Diff compares the plan before (nil for the first one) with the plan now.
// analysis is the analysis the new plan was built from; it explains why a step
// went away. done holds the goal's completion records that have not been
// retracted: they decide which removals are the developer's own work and are
// listed as preserved, because finishing a step never erases it.
func Diff(before *Snapshot, now Plan, analysis Analysis, done []Evidence) []Change {
	if before == nil {
		return nil
	}
	var changes []Change
	old := map[string]Step{}
	for _, s := range before.Plan.Steps {
		old[s.ID] = s
	}
	current := map[string]Step{}
	for _, s := range now.Steps {
		current[s.ID] = s
	}
	completed := map[string]bool{}
	for _, e := range done {
		completed[e.Ref] = true
	}

	for _, s := range now.Steps {
		prev, existed := old[s.ID]
		switch {
		case !existed:
			changes = append(changes, Change{
				Kind: ChangeAdded, StepID: s.ID, Name: s.Name, Aspect: s.Aspect,
				Code: "ADDED_" + s.Reason.Code, Text: s.Reason.Text, NewMinutes: s.Minutes,
			})
		case prev.From != s.From || prev.Target != s.Target || prev.Minutes != s.Minutes:
			changes = append(changes, Change{
				Kind: ChangeChanged, StepID: s.ID, Name: s.Name, Aspect: s.Aspect,
				Code: "CHANGED", Text: changedText(prev, s), OldMinutes: prev.Minutes, NewMinutes: s.Minutes,
			})
		case prev.Must != s.Must || prev.MustTarget != s.MustTarget || prev.MustFrom != s.MustFrom:
			// The same work, now required or nice to have (audit finding G-05).
			changes = append(changes, Change{
				Kind: ChangeChanged, StepID: s.ID, Name: s.Name, Aspect: s.Aspect,
				Code: "PRIORITY_CHANGED", Text: fmt.Sprintf("%s (%s) stays on the path, now %s.", s.Name, s.Aspect, priority(s)),
				OldMinutes: prev.Minutes, NewMinutes: s.Minutes,
			})
		case prev.Reason.Code != s.Reason.Code:
			// Same step, same size, but the evidence behind it moved, for example a
			// check that is now inconclusive. A saved version always says why.
			changes = append(changes, Change{
				Kind: ChangeChanged, StepID: s.ID, Name: s.Name, Aspect: s.Aspect,
				Code: "REASON_CHANGED", Text: fmt.Sprintf("%s (%s) stays on the path, for a new reason. %s", s.Name, s.Aspect, s.Reason.Text),
				OldMinutes: prev.Minutes, NewMinutes: s.Minutes,
			})
		case !slices.Equal(prev.Needs(), s.Needs()):
			changes = append(changes, Change{
				Kind: ChangeChanged, StepID: s.ID, Name: s.Name, Aspect: s.Aspect,
				Code: "PREREQUISITES_CHANGED", Text: prereqText(s, current),
				OldMinutes: prev.Minutes, NewMinutes: s.Minutes,
			})
		}
	}
	for _, s := range before.Plan.Steps {
		if _, stays := current[s.ID]; stays {
			continue
		}
		code, text := removalReason(s, completed[CompletionRef(s.ID, before.Seq)], analysis)
		changes = append(changes, Change{
			Kind: ChangeRemoved, StepID: s.ID, Name: s.Name, Aspect: s.Aspect,
			Code: code, Text: text, OldMinutes: s.Minutes,
		})
	}
	for _, e := range done {
		changes = append(changes, Change{
			Kind: ChangePreserved, StepID: strings.SplitN(e.Ref, "@", 2)[0], Name: e.Name, Aspect: e.Aspect,
			Code: "COMPLETED_KEPT", Text: fmt.Sprintf("You completed %s (%s) to level %d. It stays on record whatever the path does.", e.Name, e.Aspect, e.Level),
		})
	}

	order := map[ChangeKind]int{ChangeAdded: 0, ChangeRemoved: 1, ChangeChanged: 2, ChangePreserved: 3}
	slices.SortFunc(changes, func(a, b Change) int {
		return cmp.Or(cmp.Compare(order[a.Kind], order[b.Kind]), strings.Compare(a.StepID, b.StepID), strings.Compare(a.Text, b.Text))
	})
	return changes
}

func changedText(old, now Step) string {
	var because []string
	if old.From != now.From {
		because = append(because, fmt.Sprintf("your starting level changed from %d to %d", old.From, now.From))
	}
	if old.Target != now.Target {
		because = append(because, fmt.Sprintf("the target level changed from %d to %d", old.Target, now.Target))
	}
	if len(because) == 0 {
		because = append(because, "the estimate was recalculated")
	}
	return fmt.Sprintf("%s (%s): estimated time changed from %d to %d minutes because %s.",
		now.Name, now.Aspect, old.Minutes, now.Minutes, strings.Join(because, " and "))
}

func priority(s Step) string {
	switch {
	case s.Must && s.MustFrom > 0:
		return fmt.Sprintf("required from level %d to level %d, and nice to have between level %d and level %d", s.MustFrom, s.MustTarget, s.From, s.Target)
	case s.Must && s.MustTarget > 0:
		return fmt.Sprintf("required to level %d and nice to have to level %d", s.MustTarget, s.Target)
	case s.Must:
		return "required"
	}
	return "nice to have"
}

// prereqText says what a step now waits for on the path.
func prereqText(s Step, steps map[string]Step) string {
	var waits []string
	for _, id := range s.Needs() {
		if dep, ok := steps[id]; ok {
			waits = append(waits, fmt.Sprintf("%s (%s)", dep.Name, dep.Aspect))
		}
	}
	if len(waits) == 0 {
		return fmt.Sprintf("%s (%s) stays on the path and no longer waits for another step.", s.Name, s.Aspect)
	}
	return fmt.Sprintf("%s (%s) stays on the path and now comes after %s.", s.Name, s.Aspect, joinNames(waits))
}

// removalReason explains why a step of the earlier path is gone, using the
// facts the new path was built from.
func removalReason(s Step, completed bool, an Analysis) (code, text string) {
	if completed {
		return "REMOVED_COMPLETED", fmt.Sprintf("You marked %s (%s) as completed.", s.Name, s.Aspect)
	}
	gap, known := an.Gap(s.Skill)
	if !known {
		return "REMOVED_NOT_NEEDED", fmt.Sprintf("Nothing in your confirmed requirements needs %s (%s) any more, or your profile now covers it.", s.Name, s.Aspect)
	}
	switch {
	case gap.Role == RoleExcluded || gap.Role == RoleUndecided:
		return "REMOVED_NOT_REQUIRED", fmt.Sprintf("%s is no longer a required or nice-to-have requirement.", s.Name)
	case gap.Route == RouteNotNeeded:
		return "REMOVED_ALTERNATIVE", fmt.Sprintf("%s is not needed: another alternative in its group covers it.", s.Name)
	case gap.Route == RoutePending:
		return "REMOVED_ROUTE_PENDING", fmt.Sprintf("%s belongs to a group of alternatives with no route chosen yet.", s.Name)
	}
	for _, a := range gap.Aspects {
		if a.Aspect != s.Aspect {
			continue
		}
		if a.Verdict.Status == StatusSupported {
			return "REMOVED_SUPPORTED", fmt.Sprintf("A passed check now supports %s (%s) at level %d.", s.Name, s.Aspect, a.State.Supported)
		}
		return "REMOVED_STATUS_CHANGED", fmt.Sprintf("%s (%s) is now: %s. %s", s.Name, s.Aspect, a.Verdict.Status.Label(), a.Verdict.Why)
	}
	return "REMOVED_NOT_NEEDED", fmt.Sprintf("%s (%s) is no longer part of the requirement.", s.Name, s.Aspect)
}
