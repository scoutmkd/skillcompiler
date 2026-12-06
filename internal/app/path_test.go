package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
)

// confirmedGoal creates a goal on the profile whose requirements are decided
// by importance (keyed by skill name) and confirmed.
func confirmedGoal(t *testing.T, s *Service, profile int64, decisions map[string]Judgement) int64 {
	t.Helper()
	return confirmedGoalText(t, s, profile, "Fictional role needing SQL, PostgreSQL, Pandas and Python.", decisions)
}

// confirmedGoalText is confirmedGoal for a goal described by text.
func confirmedGoalText(t *testing.T, s *Service, profile int64, text string, decisions map[string]Judgement) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := s.CreateGoal(ctx, profile, learning.KindJob, "Fictional role", text)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Goal(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range v.Requirements {
		j, ok := decisions[r.Name]
		if !ok {
			j = Judgement{Importance: learning.NotRequired, AltGroup: KeepGroup}
		}
		if err := s.UpdateRequirement(ctx, id, r.ID, j); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ConfirmRequirements(ctx, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func recalculate(t *testing.T, s *Service, goal int64) {
	t.Helper()
	if _, err := s.RecalculatePath(context.Background(), goal); err != nil {
		t.Fatal(err)
	}
}

func decide(imp learning.Importance, concept, practice learning.Level) Judgement {
	return Judgement{Concept: concept, Practice: practice, Importance: imp, AltGroup: KeepGroup}
}

func stepIDs(v PathView) []string {
	var out []string
	for _, s := range v.Steps {
		out = append(out, s.ID)
	}
	return out
}

func TestCompilePathAndFindTheNextStep(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{
		"SQL": decide(learning.Must, 0, 2), "PostgreSQL": decide(learning.Must, 0, 2), "Pandas": decide(learning.Nice, 0, 1),
	})

	before, err := s.Path(ctx, goal)
	if err != nil || !before.Ready || before.Snapshot != nil || !before.Stale {
		t.Fatalf("before compiling: %+v, %v", before, err)
	}
	if created, err := s.RecalculatePath(ctx, goal); err != nil || !created {
		t.Fatalf("compile: %v, %v", created, err)
	}
	v, err := s.Path(ctx, goal)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"learn:px:92:practice", "learn:px:14:practice", "learn:px:75:practice", "learn:px:173:practice"}
	if got := stepIDs(v); !slices.Equal(got, want) {
		t.Errorf("steps = %v\nwant    %v", got, want)
	}
	if v.NextStep == nil || v.NextStep.ID != "learn:px:92:practice" || !v.NextStep.Next || v.Stale {
		t.Errorf("next = %+v, stale = %v", v.NextStep, v.Stale)
	}
	if v.Weeks < 1 {
		t.Errorf("weeks = %d", v.Weeks)
	}
	// Nothing changed, so recalculating adds no version.
	if created, err := s.RecalculatePath(ctx, goal); err != nil || created {
		t.Errorf("unchanged recalculation: %v, %v", created, err)
	}
	if all, _ := s.store.Plans(ctx, goal); len(all) != 1 {
		t.Errorf("%d snapshots", len(all))
	}
}

func TestCompletionIsNotAssessedProficiency(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	if _, err := s.RecalculatePath(ctx, goal); err != nil {
		t.Fatal(err)
	}

	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); err != nil {
		t.Fatal(err)
	}
	comp, _ := st.Competency(ctx, pid)
	state := comp.State("px:92", learning.Practice)
	if state.Completed != 2 || state.Supported != 0 {
		t.Errorf("state = %+v: completing must not create support", state)
	}

	v, _ := s.Path(ctx, goal)
	// The learning step is replaced by a check, because completion proves nothing.
	if got := stepIDs(v); !slices.Equal(got, []string{"verify:px:92:practice"}) || v.NextStep != nil {
		t.Errorf("steps = %v, next = %+v", got, v.NextStep)
	}
	if len(v.Ledger) != 1 || v.Ledger[0].Name != "SQL" || v.Ledger[0].Level != 2 {
		t.Errorf("ledger = %+v", v.Ledger)
	}
	changes := v.Snapshot.Changes
	kinds := map[learning.ChangeKind]string{}
	for _, c := range changes {
		kinds[c.Kind] = c.Code
	}
	if kinds[learning.ChangeRemoved] != "REMOVED_COMPLETED" || kinds[learning.ChangePreserved] != "COMPLETED_KEPT" || kinds[learning.ChangeAdded] != "ADDED_VERIFY_COMPLETED_UNASSESSED" {
		t.Errorf("changes = %+v", changes)
	}

	var inputErr *InputError
	if err := s.CompleteStep(ctx, goal, "verify:px:92:practice"); !errors.As(err, &inputErr) {
		t.Errorf("a check cannot be marked done: %v", err)
	}
	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); !errors.As(err, &inputErr) {
		t.Errorf("a step that is no longer on the path: %v", err)
	}
}

func TestCompletedWorkIsPreservedWhenRequirementsChange(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2), "Pandas": decide(learning.Nice, 0, 1)})
	recalculate(t, s, goal)
	if err := s.CompleteStep(ctx, goal, "learn:px:75:practice"); err != nil {
		t.Fatal(err)
	}

	// The developer drops Pandas and confirms again: the Python step is no longer needed.
	v, _ := s.Goal(ctx, goal)
	for _, r := range v.Requirements {
		if r.Name == "Pandas" {
			if err := s.UpdateRequirement(ctx, goal, r.ID, decide(learning.NotRequired, 0, 0)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Until they confirm, the old path is shown as out of date and cannot be changed.
	stale, _ := s.Path(ctx, goal)
	if stale.Ready || !stale.Stale || stale.Gate == "" {
		t.Errorf("an edited goal must not allow path changes: %+v", stale)
	}
	var inputErr *InputError
	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); !errors.As(err, &inputErr) {
		t.Errorf("completion on an unconfirmed edit: %v", err)
	}
	if err := s.ConfirmRequirements(ctx, goal); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecalculatePath(ctx, goal); err != nil {
		t.Fatal(err)
	}

	after, _ := s.Path(ctx, goal)
	if len(after.Ledger) != 1 || after.Ledger[0].Name != "Python" {
		t.Errorf("completed work was lost: %+v", after.Ledger)
	}
	codes := map[string]bool{}
	for _, c := range after.Snapshot.Changes {
		codes[c.Code] = true
	}
	if !codes["COMPLETED_KEPT"] {
		t.Errorf("completed work not reported as kept: %+v", after.Snapshot.Changes)
	}
}

func TestUndoRetractsButKeepsTheRecord(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)
	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Path(ctx, goal)

	if err := s.UndoCompletion(ctx, goal, v.Ledger[0].RecordID); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Path(ctx, goal)
	if got := stepIDs(after); !slices.Equal(got, []string{"learn:px:92:practice"}) || len(after.Ledger) != 0 {
		t.Errorf("steps = %v, ledger = %+v", got, after.Ledger)
	}
	log, _ := st.Evidence(ctx, pid)
	if len(log) != 2 || log[0].Kind != learning.Completion || log[1].Kind != learning.Retraction || log[1].Retracts != log[0].ID {
		t.Errorf("the log must keep both records: %+v", log)
	}
	if err := s.UndoCompletion(ctx, goal, v.Ledger[0].RecordID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("undoing twice: %v", err)
	}
}

func TestCompletionsStayWithTheirProfile(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	ada, grace := profileFor(t, s), profileFor(t, s)
	decisions := map[string]Judgement{"SQL": decide(learning.Must, 0, 2)}
	adaGoal, graceGoal := confirmedGoal(t, s, ada, decisions), confirmedGoal(t, s, grace, decisions)
	recalculate(t, s, adaGoal)
	recalculate(t, s, graceGoal)

	if err := s.CompleteStep(ctx, adaGoal, "learn:px:92:practice"); err != nil {
		t.Fatal(err)
	}
	g, _ := s.Path(ctx, graceGoal)
	if len(g.Ledger) != 0 || g.Stale || !slices.Equal(stepIDs(g), []string{"learn:px:92:practice"}) {
		t.Errorf("Grace's path changed because of Ada: %+v", g)
	}
	if log, _ := st.Evidence(ctx, grace); len(log) != 0 {
		t.Errorf("Grace's log = %+v", log)
	}
	// A goal cannot be used to touch another goal's steps either.
	var inputErr *InputError
	if err := s.CompleteStep(ctx, graceGoal, "learn:px:999:practice"); !errors.As(err, &inputErr) {
		t.Errorf("unknown step: %v", err)
	}
}

func TestProfileChangesMakeThePathStaleAndRecalculateExplainsThem(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 3)})
	recalculate(t, s, goal)
	fresh, _ := s.Path(ctx, goal)
	if fresh.Stale {
		t.Fatal("a fresh path is stale")
	}

	if err := s.SetClaim(ctx, pid, "SQL", 0, 1); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Path(ctx, goal)
	if !v.Stale || len(v.Preview) != 1 || v.Preview[0].Kind != learning.ChangeChanged || v.Preview[0].NewMinutes >= v.Preview[0].OldMinutes {
		t.Fatalf("preview = %+v", v.Preview)
	}
	if created, err := s.RecalculatePath(ctx, goal); err != nil || !created {
		t.Fatalf("recalculate: %v, %v", created, err)
	}
	after, _ := s.Path(ctx, goal)
	if after.Stale || after.Snapshot.Seq != 2 || after.Snapshot.Trigger != "recalculated" {
		t.Errorf("after = %+v", after.Snapshot)
	}
	// The first version is kept unchanged.
	if len(after.History) != 2 || after.History[1].Plan.Steps[0].From != 0 {
		t.Errorf("history = %+v", after.History)
	}
}

func TestCompletingTheSameStepConcurrentlyWorksOnce(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)

	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = s.CompleteStep(ctx, goal, "learn:px:92:practice")
		}()
	}
	wg.Wait()

	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		}
	}
	log, _ := st.Evidence(ctx, pid)
	if ok != 1 || len(log) != 1 {
		t.Errorf("%d succeeded, %d records: completion must be recorded once", ok, len(log))
	}
	if all, _ := st.Plans(ctx, goal); len(all) != 2 {
		t.Errorf("%d snapshots, want 2", len(all))
	}
}

// Review finding: a requirement the graph does not know (custom) must not stop
// the path from being built.
func TestCustomSkillRequirementCompiles(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	if err := s.AddRequirement(ctx, goal, "Rust", decide(learning.Must, 0, 2)); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmRequirements(ctx, goal); err != nil {
		t.Fatal(err)
	}
	recalculate(t, s, goal)
	v, err := s.Path(ctx, goal)
	if err != nil {
		t.Fatalf("path with a custom skill: %v", err)
	}
	found := false
	for _, st := range v.Steps {
		found = found || (st.Name == "Rust" && st.Minutes > 0)
	}
	if !found {
		t.Errorf("no step for the custom skill: %v", stepIDs(v))
	}
}

// Review finding: finishing a step must not quietly apply other pending changes
// as if the completion had caused them.
func TestCompletionKeepsOtherPendingChangesApart(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2), "PostgreSQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)

	// A claim changes the inputs; the developer has not recalculated.
	if err := s.SetClaim(ctx, pid, "SQL", 0, 1); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Path(ctx, goal); !v.Stale {
		t.Fatal("the claim should make the saved path out of date")
	}
	if err := s.CompleteStep(ctx, goal, "learn:px:14:practice"); err != nil {
		t.Fatal(err)
	}

	all, _ := s.store.Plans(ctx, goal)
	if len(all) != 3 {
		t.Fatalf("%d snapshots, want the original, the pending changes, and the completion", len(all))
	}
	completion, pending := all[0], all[1]
	if completion.Trigger != "completed a step" || pending.Trigger != "recalculated before completed a step" {
		t.Errorf("triggers: %q, %q", pending.Trigger, completion.Trigger)
	}
	for _, c := range completion.Changes {
		if strings.Contains(c.StepID, "px:92") && c.Kind != learning.ChangePreserved {
			t.Errorf("the SQL change belongs to the claim, not to the completion: %+v", c)
		}
	}
}
