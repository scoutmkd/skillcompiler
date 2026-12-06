package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
)

// StepView is a step of the current path with its place in it.
type StepView struct {
	learning.Step
	Number int
	Next   bool // the first learning step: the one to do now
}

// LedgerRow is one piece of completed work. Completed work is not assessed
// proficiency: it appears here, not in the "supported" column.
type LedgerRow struct {
	RecordID int64
	Name     string
	Aspect   learning.Aspect
	Level    learning.Level
	Activity string
}

// PathView is what the path page shows.
type PathView struct {
	Goal    learning.Goal
	Profile learning.Profile

	Ready bool   // the requirements are confirmed and unchanged since
	Gate  string // why not, when not Ready

	Snapshot  *learning.Snapshot // the latest saved path, if any
	Steps     []StepView
	Stale     bool              // the inputs now give a different path
	Preview   []learning.Change // what recalculating would change
	Ledger    []LedgerRow       // completed work, oldest first
	History   []learning.Snapshot
	Weeks     int // estimated weeks of learning at the profile's weekly time, rounded up
	NextStep  *StepView
	Unchecked int // verify steps that cannot be closed yet
}

// CompileError means the taxonomy could not be turned into a path.
type CompileError struct{ Err error }

func (e *CompileError) Error() string { return "compile path: " + e.Err.Error() }
func (e *CompileError) Unwrap() error { return e.Err }

// pathInputs gathers what a path is built from. The caller holds s.mu when the
// result will be written.
type pathInputs struct {
	goal    learning.Goal
	profile learning.Profile
	log     []learning.Evidence
}

func (s *Service) inputs(ctx context.Context, goalID int64) (pathInputs, error) {
	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return pathInputs{}, err
	}
	p, err := s.store.Profile(ctx, g.ProfileID)
	if err != nil {
		return pathInputs{}, err
	}
	log, err := s.store.Evidence(ctx, g.ProfileID)
	if err != nil {
		return pathInputs{}, err
	}
	return pathInputs{goal: g, profile: p, log: log}, nil
}

// compile builds the path for the goal from the evidence log plus any records
// about to be added. Records not yet stored get provisional IDs that sort last.
func (s *Service) compile(ctx context.Context, in pathInputs, extra ...learning.Evidence) (learning.Plan, learning.Analysis, error) {
	log := slices.Clone(in.log)
	next := int64(1)
	for _, e := range log {
		next = max(next, e.ID+1)
	}
	for i, e := range extra {
		e.ID = next + int64(i)
		log = append(log, e)
	}
	comp := learning.Fold(log)

	reqs, err := s.store.Requirements(ctx, in.goal.ID)
	if err != nil {
		return learning.Plan{}, learning.Analysis{}, err
	}
	choices, err := s.store.AltChoices(ctx, in.goal.ID)
	if err != nil {
		return learning.Plan{}, learning.Analysis{}, err
	}
	domain := make([]learning.Requirement, len(reqs))
	for i, r := range reqs {
		domain[i] = r.Requirement
	}
	an := learning.Analyse(domain, comp, s.tax, choices)
	plan, err := learning.BuildPlan(an, comp, s.tax)
	if err != nil {
		return learning.Plan{}, learning.Analysis{}, &CompileError{Err: err}
	}
	return plan, an, nil
}

// ready reports whether a path may be compiled, and if not, why.
func ready(g learning.Goal) (bool, string) {
	switch {
	case !g.Confirmed:
		return false, "Confirm the requirements first, so nothing the AI merely proposed becomes part of your path."
	case g.Edited():
		return false, "You changed the requirements after confirming them. Confirm them again to refresh the path."
	}
	return true, ""
}

// completions returns the goal's completion records that have not been retracted.
func completions(log []learning.Evidence, goalID int64) []learning.Evidence {
	retracted := learning.RetractedIDs(log)
	var out []learning.Evidence
	for _, e := range log {
		if e.Kind == learning.Completion && e.Goal == goalID && !retracted[e.ID] {
			out = append(out, e)
		}
	}
	return out
}

// Path returns the saved path with everything needed to read and act on it.
func (s *Service) Path(ctx context.Context, goalID int64) (PathView, error) {
	in, err := s.inputs(ctx, goalID)
	if err != nil {
		return PathView{}, err
	}
	v := PathView{Goal: in.goal, Profile: in.profile}
	v.Ready, v.Gate = ready(in.goal)

	latest, ok, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return PathView{}, err
	}
	if v.History, err = s.store.Plans(ctx, goalID); err != nil {
		return PathView{}, err
	}
	done := completions(in.log, goalID)
	for _, e := range done {
		v.Ledger = append(v.Ledger, LedgerRow{RecordID: e.ID, Name: e.Name, Aspect: e.Aspect, Level: e.Level, Activity: e.Note})
	}

	if ok {
		v.Snapshot = &latest
		next := true
		for i, step := range latest.Plan.Steps {
			sv := StepView{Step: step, Number: i + 1}
			if step.Kind == learning.StepVerify {
				v.Unchecked++
			} else if next {
				sv.Next, next = true, false
			}
			v.Steps = append(v.Steps, sv)
			if sv.Next {
				v.NextStep = &v.Steps[len(v.Steps)-1]
			}
		}
		if mins := in.profile.WeeklyMinutes; mins > 0 {
			v.Weeks = (latest.Plan.LearnMinutes() + mins - 1) / mins
		}
	}

	switch {
	case !v.Ready:
		v.Stale = ok
	default:
		plan, an, err := s.compile(ctx, in)
		if err != nil {
			return PathView{}, err
		}
		v.Stale = !ok || plan.Hash() != latest.Hash
		if v.Stale && ok {
			v.Preview = learning.Diff(&latest, plan, an, done)
		}
	}
	return v, nil
}

// RecalculatePath compiles the path from the current requirements and evidence
// and saves it as a new snapshot if it differs from the latest. It reports
// whether a new snapshot was saved.
func (s *Service) RecalculatePath(ctx context.Context, goalID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	in, err := s.inputs(ctx, goalID)
	if err != nil {
		return false, err
	}
	if ok, why := ready(in.goal); !ok {
		return false, &InputError{why}
	}
	plan, an, err := s.compile(ctx, in)
	if err != nil {
		return false, err
	}
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return false, err
	}
	if have && latest.Hash == plan.Hash() {
		return false, nil
	}
	trigger := "first path"
	var before *learning.Snapshot
	if have {
		trigger, before = "recalculated", &latest
	}
	changes := learning.Diff(before, plan, an, completions(in.log, goalID))
	_, err = s.store.SavePlan(context.WithoutCancel(ctx), goalID, trigger, plan, changes, time.Now())
	return err == nil, err
}

const maxNoteRunes = learning.MaxNoteRunes - 20

func shorten(s string) string {
	r := []rune(s)
	if len(r) <= maxNoteRunes {
		return s
	}
	return string(r[:maxNoteRunes]) + "…"
}

// CompleteStep records that the developer finished a learning step and saves the
// recalculated path in the same transaction. Finishing learning is recorded as
// completion: it never raises assessed proficiency.
func (s *Service) CompleteStep(ctx context.Context, goalID int64, stepID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	in, err := s.inputs(ctx, goalID)
	if err != nil {
		return err
	}
	if ok, why := ready(in.goal); !ok {
		return &InputError{why}
	}
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return err
	}
	step, found := learning.Step{}, false
	if have {
		step, found = latest.Plan.Step(stepID)
	}
	switch {
	case !found:
		return &InputError{"That step is not on your current path. Reload the page and try again."}
	case step.Kind != learning.StepLearn:
		return &InputError{"A check cannot be marked done: it is closed by taking the check."}
	}
	ref := learning.CompletionRef(step.ID, latest.Seq)
	if slices.ContainsFunc(completions(in.log, goalID), func(e learning.Evidence) bool { return e.Ref == ref }) {
		return &InputError{"You already marked that step complete."}
	}

	done := learning.Evidence{
		Profile: in.goal.ProfileID, Skill: step.Skill, Name: step.Name, Aspect: step.Aspect,
		Kind: learning.Completion, Level: step.Target, Ref: ref, Goal: goalID,
		Note: shorten(step.Activity), At: time.Now(),
	}
	return s.saveAfter(ctx, in, latest, "completed a step", done, append(completions(in.log, goalID), done))
}

// UndoCompletion retracts a completion record the developer entered by mistake.
// The record stays on file, marked retracted, and the path is recalculated.
func (s *Service) UndoCompletion(ctx context.Context, goalID, recordID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	in, err := s.inputs(ctx, goalID)
	if err != nil {
		return err
	}
	if ok, why := ready(in.goal); !ok {
		return &InputError{why}
	}
	var target *learning.Evidence
	for _, e := range completions(in.log, goalID) {
		if e.ID == recordID {
			target = &e
		}
	}
	if target == nil {
		return fmt.Errorf("completion %d: %w", recordID, store.ErrNotFound)
	}
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return err
	}
	retraction := learning.Evidence{
		Profile: in.goal.ProfileID, Kind: learning.Retraction, Retracts: recordID,
		Goal: goalID, Note: "undone by the developer", At: time.Now(),
	}
	var remaining []learning.Evidence
	for _, e := range completions(in.log, goalID) {
		if e.ID != recordID {
			remaining = append(remaining, e)
		}
	}
	if !have {
		return s.store.AppendEvidenceBatch(ctx, []learning.Evidence{retraction})
	}
	return s.saveAfter(ctx, in, latest, "undid a completion", retraction, remaining)
}

// saveAfter compiles the path as it will be once record is stored, then stores
// the record and the new snapshot together.
func (s *Service) saveAfter(ctx context.Context, in pathInputs, before learning.Snapshot, trigger string, record learning.Evidence, done []learning.Evidence) error {
	plan, an, err := s.compile(ctx, in, record)
	if err != nil {
		return err
	}
	save := context.WithoutCancel(ctx) // finish the write even if the page is closed
	if plan.Hash() == before.Hash {
		return s.store.AppendEvidenceBatch(save, []learning.Evidence{record})
	}
	changes := learning.Diff(&before, plan, an, done)
	_, err = s.store.SavePlan(save, in.goal.ID, trigger, plan, changes, time.Now(), record)
	return err
}
