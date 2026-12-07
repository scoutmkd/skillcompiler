package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// StepView is a step of the current path with its place in it.
type StepView struct {
	learning.Step
	Number int
	Next   bool // the first learning step: the one to do now
	// Blocked names the prerequisites, still learning steps on this path, that
	// must be marked done before this step can be.
	Blocked string

	// For a check: how many curated assessments exist for exactly this step, and
	// how many of them this profile has not taken yet. Zero means unsupported.
	Assessments int
	Untaken     int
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

	Snapshot *learning.Snapshot // the latest saved path, if any
	Steps    []StepView
	Stale    bool              // the inputs now give a different path
	Preview  []learning.Change // what recalculating would change
	Ledger   []LedgerRow       // completed work, oldest first
	History  []learning.Snapshot
	Weeks    int // estimated weeks of learning at the profile's weekly time, rounded up
	// CheckMinutes is the estimated time of the checks still to take, which the
	// learning effort leaves out (audit finding U-01).
	CheckMinutes int
	NextStep     *StepView
	Unchecked    int // verify steps: checks still to take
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

// requirements loads a goal's requirements and the developer's route choices.
func (s *Service) requirements(ctx context.Context, goalID int64) ([]learning.Requirement, map[int]taxonomy.ID, error) {
	reqs, err := s.store.Requirements(ctx, goalID)
	if err != nil {
		return nil, nil, err
	}
	choices, err := s.store.AltChoices(ctx, goalID)
	if err != nil {
		return nil, nil, err
	}
	domain := make([]learning.Requirement, len(reqs))
	for i, r := range reqs {
		domain[i] = r.Requirement
	}
	return domain, choices, nil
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

	domain, choices, err := s.requirements(ctx, in.goal.ID)
	if err != nil {
		return learning.Plan{}, learning.Analysis{}, err
	}
	plan, an, err := learning.PlanFor(domain, comp, s.tax, choices)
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
		attempts, err := s.store.Attempts(ctx, in.goal.ProfileID)
		if err != nil {
			return PathView{}, err
		}
		taken := takenSets(attempts)
		next := true
		for i, step := range latest.Plan.Steps {
			sv := StepView{Step: step, Number: i + 1}
			if b := latest.Plan.Blockers(step.ID); len(b) > 0 {
				sv.Blocked = prereqNames(b)
			}
			if step.Kind == learning.StepVerify {
				for _, set := range s.bank.For(step.Skill, step.Aspect, step.Target) {
					sv.Assessments++
					if _, was := taken[set.ID]; !was {
						sv.Untaken++
					}
				}
				v.Unchecked++
			} else if next {
				sv.Next, next = true, false
			}
			v.Steps = append(v.Steps, sv)
			if sv.Next {
				v.NextStep = &v.Steps[len(v.Steps)-1]
			}
		}
		v.CheckMinutes = latest.Plan.TotalMinutes() - latest.Plan.LearnMinutes()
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

// prereqNames writes prerequisites as "SQL at level 1 and Python at level 2".
func prereqNames(ps []learning.Prereq) string {
	var out strings.Builder
	for i, p := range ps {
		switch {
		case i > 0 && i == len(ps)-1:
			out.WriteString(" and ")
		case i > 0:
			out.WriteString(", ")
		}
		fmt.Fprintf(&out, "%s at level %d", p.Name, int(p.Level))
	}
	return out.String()
}

const maxNoteRunes = learning.MaxNoteRunes - 20

func shorten(s string) string {
	r := []rune(s)
	if len(r) <= maxNoteRunes {
		return s
	}
	return string(r[:maxNoteRunes]) + "…"
}

// CompleteStep records that the developer finished a learning step of the
// latest saved path. It is for callers that have just read that path; a page
// form uses CompleteStepAt, which names the version it showed.
func (s *Service) CompleteStep(ctx context.Context, goalID int64, stepID string) error {
	return s.completeStep(ctx, goalID, 0, stepID)
}

// CompleteStepAt records that the developer finished a learning step of path
// version seq, the version the page showed, and saves the recalculated path in
// the same transaction. Finishing learning is recorded as completion: it never
// raises assessed proficiency.
//
// It is refused, with nothing written, when seq is no longer the latest version
// (the step's target may have changed since: audit finding G-03), or when a
// prerequisite of the step still needs learning on the path as it stands now
// (G-02). Prerequisites are checked against the path compiled from the current
// requirements and evidence, so one covered since the page was shown, for
// example by a new claim, no longer blocks.
func (s *Service) CompleteStepAt(ctx context.Context, goalID int64, seq int, stepID string) error {
	if seq < 1 {
		return &InputError{staleCompletion}
	}
	return s.completeStep(ctx, goalID, seq, stepID)
}

const staleCompletion = "Your path changed since this page was loaded, so nothing was recorded. Open your path again and mark the step there."

// completeStep does the work of both: seq zero means the latest version.
func (s *Service) completeStep(ctx context.Context, goalID int64, seq int, stepID string) error {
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
	if have && seq != 0 && seq != latest.Seq {
		return &InputError{staleCompletion}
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
	current, _, err := s.compile(ctx, in)
	if err != nil {
		return err
	}
	if blockers := current.Blockers(stepID); len(blockers) > 0 {
		return &InputError{fmt.Sprintf("%s comes after %s, which still needs learning first. Mark that step complete first; nothing was recorded.",
			step.Name, prereqNames(blockers))}
	}

	done := learning.Evidence{
		Profile: in.goal.ProfileID, Skill: step.Skill, Name: step.Name, Aspect: step.Aspect,
		Kind: learning.Completion, Level: step.Target, Ref: ref, Goal: goalID,
		Note: shorten(step.Activity), At: time.Now(),
	}
	return s.saveAfter(ctx, in, latest, "completed a step", done, completions(in.log, goalID), append(completions(in.log, goalID), done))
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
		if slices.ContainsFunc(in.log, func(e learning.Evidence) bool {
			return e.ID == recordID && e.Goal == goalID && e.Kind == learning.Completion
		}) {
			return &InputError{"That completion was already undone. It stays on file, marked as undone."}
		}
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
	return s.saveAfter(ctx, in, latest, "undid a completion", retraction, completions(in.log, goalID), remaining)
}

// saveAfter stores record and the path that follows from it, together.
func (s *Service) saveAfter(ctx context.Context, in pathInputs, before learning.Snapshot, trigger string, record learning.Evidence, doneBefore, doneAfter []learning.Evidence) error {
	saves, err := s.snapshotsFor(ctx, in, before, trigger, record, doneBefore, doneAfter)
	if err != nil {
		return err
	}
	save := context.WithoutCancel(ctx) // finish the write even if the page is closed
	if len(saves) == 0 {
		return s.store.AppendEvidenceBatch(save, []learning.Evidence{record})
	}
	_, err = s.store.SavePlans(save, in.goal.ID, time.Now(), saves, []learning.Evidence{record})
	return err
}

// snapshotsFor works out which snapshots to store once record is added; none
// when the record leaves the path as it was.
//
// If the saved path was already out of date (the developer changed a claim or a
// route and has not recalculated), those changes are stored first as their own
// snapshot. The change caused by record is then a snapshot of its own, so its
// diff shows only what record did and nothing else is quietly mixed in.
func (s *Service) snapshotsFor(ctx context.Context, in pathInputs, before learning.Snapshot, trigger string, record learning.Evidence, doneBefore, doneAfter []learning.Evidence) ([]store.PlanSave, error) {
	current, currentAn, err := s.compile(ctx, in)
	if err != nil {
		return nil, err
	}
	after, afterAn, err := s.compile(ctx, in, record)
	if err != nil {
		return nil, err
	}
	if after.Hash() == current.Hash() {
		return nil, nil
	}
	var saves []store.PlanSave
	base := &before
	if current.Hash() != before.Hash {
		saves = append(saves, store.PlanSave{
			Trigger: "recalculated before " + trigger, Plan: current,
			Changes: learning.Diff(&before, current, currentAn, doneBefore),
		})
		// Completion refs name the version the developer was looking at, so the
		// stand-in keeps that number for the comparison.
		base = &learning.Snapshot{Seq: before.Seq, Hash: current.Hash(), Plan: current}
	}
	saves = append(saves, store.PlanSave{Trigger: trigger, Plan: after, Changes: learning.Diff(base, after, afterAn, doneAfter)})
	return saves, nil
}
