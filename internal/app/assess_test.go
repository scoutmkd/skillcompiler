package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
)

// answers builds a submission with the first right questions answered correctly
// and the rest answered wrongly.
func answers(t *testing.T, setID string, right int) map[string]string {
	t.Helper()
	set, ok := assess.Default().Set(setID)
	if !ok {
		t.Fatalf("no probe set %s", setID)
	}
	out := map[string]string{}
	for i, q := range set.Questions {
		out[q.ID] = q.Correct
		if i >= right {
			for _, o := range q.Options {
				if o.ID != q.Correct {
					out[q.ID] = o.ID
					break
				}
			}
		}
	}
	return out
}

func submit(t *testing.T, s *Service, goal int64, setID string, right int) learning.Attempt {
	t.Helper()
	nonce, err := newNonce()
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SubmitAssessment(context.Background(), goal, SubmitInput{SetID: setID, Nonce: nonce, Answers: answers(t, setID, right)})
	if err != nil {
		t.Fatalf("submit %s: %v", setID, err)
	}
	return a
}

// sqlGoal is an opportunity that needs SQL at practice level 2, for a developer
// who claims exactly that and has nothing assessed.
func sqlGoal(t *testing.T, s *Service, claim bool) (profile, goal int64) {
	t.Helper()
	profile = profileFor(t, s)
	if claim {
		if err := s.SetClaim(context.Background(), profile, "SQL", 0, 2); err != nil {
			t.Fatal(err)
		}
	}
	goal = confirmedGoal(t, s, profile, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)
	return profile, goal
}

func evidenceOfKind(log []learning.Evidence, kind learning.EvidenceKind) []learning.Evidence {
	var out []learning.Evidence
	for _, e := range log {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestPassReplacesTheCheckAndExplainsTheChange(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	before, _ := s.Path(ctx, goal)
	if got := stepIDs(before); !slices.Equal(got, []string{"verify:px:92:practice"}) || before.Steps[0].Assessments < 2 {
		t.Fatalf("before: %v, assessments %d", got, before.Steps[0].Assessments)
	}

	a := submit(t, s, goal, "sql-practice-2-a", 3)
	if a.Outcome != learning.OutcomePass || !a.Counted || a.Evidence == 0 || a.SeqAfter != a.SeqBefore+1 || a.StepID != "verify:px:92:practice" {
		t.Fatalf("attempt = %+v", a)
	}

	after, _ := s.Path(ctx, goal)
	if len(after.Steps) != 0 || after.Stale {
		t.Errorf("a pass at the level asked for should close the check: %v", stepIDs(after))
	}
	comp, _ := st.Competency(ctx, pid)
	if state := comp.State("px:92", learning.Practice); state.Supported != 2 || state.Claimed != 2 {
		t.Errorf("state = %+v", state)
	}
	if other := comp.State("px:92", learning.Concept); other.Supported != 0 {
		t.Errorf("a practice pass must not support the concept aspect: %+v", other)
	}

	res, err := s.Result(ctx, goal, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Seq != a.SeqAfter || res.MinutesAfter >= res.MinutesBefore || res.MinutesAfter != 0 {
		t.Errorf("effort %d -> %d, changed %v", res.MinutesBefore, res.MinutesAfter, res.Changed)
	}
	if len(res.Changes) != 1 || res.Changes[0].Code != "REMOVED_SUPPORTED" {
		t.Errorf("changes = %+v", res.Changes)
	}
	if res.Before.Label != "Level 2 needed: Self-reported, not assessed" || res.After.Label != "Level 2 needed: Supported by assessment" {
		t.Errorf("standing %q -> %q", res.Before.Label, res.After.Label)
	}
	if len(res.Review) != 3 || res.Review[0].Question.Why == "" || len(res.Earlier) != 1 || res.Earlier[0].Kind != learning.SelfReport {
		t.Errorf("review %d, earlier %+v", len(res.Review), res.Earlier)
	}
	if res.Statement.Limit == "" || res.Missing != "" {
		t.Errorf("statement = %+v, missing %q", res.Statement, res.Missing)
	}
}

func TestFailureAddsLearningAndKeepsTheHistory(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	a := submit(t, s, goal, "sql-practice-2-a", 1)
	if a.Outcome != learning.OutcomeFail {
		t.Fatalf("outcome %s", a.Outcome)
	}
	v, _ := s.Path(ctx, goal)
	if got := stepIDs(v); !slices.Equal(got, []string{"learn:px:92:practice"}) || v.Steps[0].From != 1 {
		t.Errorf("a failed check should add learning from level 1: %v from %d", got, v.Steps[0].From)
	}
	log, _ := st.Evidence(ctx, pid)
	if len(evidenceOfKind(log, learning.SelfReport)) != 1 || len(evidenceOfKind(log, learning.Fail)) != 1 {
		t.Errorf("the claim must stay beside the failure: %+v", log)
	}
	res, _ := s.Result(ctx, goal, a.ID)
	if res.After.Label != "Level 2 needed: Gap shown by a check" || len(res.Changes) == 0 || res.MinutesAfter <= res.MinutesBefore {
		t.Errorf("after = %q, changes %d, minutes %d -> %d", res.After.Label, len(res.Changes), res.MinutesBefore, res.MinutesAfter)
	}
}

func TestMixedResultChangesNothing(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	a := submit(t, s, goal, "sql-practice-2-a", 2)
	if a.Outcome != learning.OutcomeMixed {
		t.Fatalf("attempt = %+v", a)
	}
	comp, _ := st.Competency(ctx, pid)
	if state := comp.State("px:92", learning.Practice); state.Supported != 0 || state.Claimed != 2 {
		t.Errorf("an inconclusive result must not raise anything: %+v", state)
	}
	v, _ := s.Path(ctx, goal)
	if got := stepIDs(v); !slices.Equal(got, []string{"verify:px:92:practice"}) {
		t.Errorf("the check should remain: %v", got)
	}
	res, _ := s.Result(ctx, goal, a.ID)
	// The check stays, but its reason now says why uncertainty remains.
	if !res.Changed || len(res.Changes) != 1 || res.Changes[0].Code != "REASON_CHANGED" || res.MinutesAfter != res.MinutesBefore {
		t.Errorf("changes = %+v", res.Changes)
	}
	if v.Steps[0].Reason.Code != "VERIFY_INCONCLUSIVE_VERIFY" || res.After.Label != "Level 2 needed: Inconclusive check" || len(res.OtherSets) == 0 {
		t.Errorf("reason %q, after %q, other sets %d", v.Steps[0].Reason.Code, res.After.Label, len(res.OtherSets))
	}
}

func TestRepeatsAreRecordedButDoNotCount(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	first := submit(t, s, goal, "sql-practice-2-a", 1) // fails: the check becomes learning
	// A check is only taken while it is on the path (M7 review R4), so the
	// learning comes first and brings the check back as a re-check.
	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); err != nil {
		t.Fatal(err)
	}
	repeat := submit(t, s, goal, "sql-practice-2-a", 3)
	if repeat.Counted || repeat.SeqAfter != repeat.SeqBefore || repeat.Evidence == first.Evidence {
		t.Fatalf("a repeat must be stored, uncounted and change no path: %+v", repeat)
	}
	comp, _ := st.Competency(ctx, pid)
	state := comp.State("px:92", learning.Practice)
	if state.Supported != 0 || state.Repeats != 1 || len(state.OpenFails()) != 1 {
		t.Errorf("a repeat inflated the evidence: %+v", state)
	}
	if attempts, _ := st.Attempts(ctx, pid); len(attempts) != 2 {
		t.Errorf("%d attempts kept", len(attempts))
	}
	res, _ := s.Result(ctx, goal, repeat.ID)
	if res.Changed || !containsAll(res.Statement.Shows, "does not count") {
		t.Errorf("statement = %+v", res.Statement)
	}

	// A different probe set for the same level is a genuine recheck.
	second := submit(t, s, goal, "sql-practice-2-b", 3)
	if !second.Counted || second.Outcome != learning.OutcomePass {
		t.Fatalf("second set = %+v", second)
	}
	comp, _ = st.Competency(ctx, pid)
	if state := comp.State("px:92", learning.Practice); state.Supported != 2 || len(state.OpenFails()) != 0 {
		t.Errorf("a pass on another set should close the failure: %+v", state)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

func TestAPassSupportsOnlyItsOwnLevelAndAspect(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)
	if err := s.SetClaim(ctx, pid, "SQL", 3, 3); err != nil {
		t.Fatal(err)
	}
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 3, 3)})
	recalculate(t, s, goal)

	// A set for a level the path does not check is refused (M7 review R4).
	nonce, _ := newNonce()
	var inputErr *InputError
	if _, err := s.SubmitAssessment(ctx, goal, SubmitInput{SetID: "sql-practice-2-a", Nonce: nonce, Answers: answers(t, "sql-practice-2-a", 3)}); !errors.As(err, &inputErr) {
		t.Errorf("a level 2 set for a level 3 check: %v", err)
	}
	// A level 3 practice pass supports practice 3 only, not any concept level.
	submit(t, s, goal, "sql-practice-3-a", 3)
	comp, _ := st.Competency(ctx, pid)
	if p := comp.State("px:92", learning.Practice); p.Supported != 3 {
		t.Errorf("practice = %+v", p)
	}
	if c := comp.State("px:92", learning.Concept); c.Supported != 0 || c.Claimed != 3 {
		t.Errorf("concept = %+v", c)
	}
	v, _ := s.Path(ctx, goal)
	if slices.Contains(stepIDs(v), "verify:px:92:practice") || !slices.Contains(stepIDs(v), "verify:px:92:concept") {
		t.Errorf("only the concept check should remain: %v", stepIDs(v))
	}
	if _, err := s.SubmitAssessment(ctx, goal, SubmitInput{SetID: "sql-practice-3-a", Nonce: nonce, Answers: answers(t, "sql-practice-3-a", 3)}); !errors.As(err, &inputErr) {
		t.Errorf("a set for a check that is closed: %v", err)
	}
	// And the check offered for level 3 is a level 3 set.
	view, err := s.Assessment(ctx, goal, "verify:px:92:concept", "")
	if err != nil || view.Set.Level != 3 || view.Set.Aspect != learning.Concept {
		t.Errorf("offered %+v, %v", view.Set, err)
	}
}

func TestDuplicateSubmissionIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	nonce, _ := newNonce()
	in := SubmitInput{SetID: "sql-practice-2-a", Nonce: nonce, Answers: answers(t, "sql-practice-2-a", 3)}
	first, err := s.SubmitAssessment(ctx, goal, in)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.SubmitAssessment(ctx, goal, in)
	if err != nil || second.ID != first.ID {
		t.Fatalf("second = %+v, %v", second, err)
	}
	if attempts, _ := st.Attempts(ctx, pid); len(attempts) != 1 {
		t.Errorf("%d attempts", len(attempts))
	}
	log, _ := st.Evidence(ctx, pid)
	if len(evidenceOfKind(log, learning.Pass)) != 1 {
		t.Errorf("a duplicate produced a second pass: %+v", log)
	}
	if plans, _ := st.Plans(ctx, goal); len(plans) != 2 {
		t.Errorf("%d path versions", len(plans))
	}

	// The same nonce cannot be reused for something else.
	other := in
	other.SetID = "sql-practice-2-b"
	other.Answers = answers(t, "sql-practice-2-b", 3)
	var inputErr *InputError
	if _, err := s.SubmitAssessment(ctx, goal, other); !errors.As(err, &inputErr) {
		t.Errorf("reusing a form for another set: %v", err)
	}
}

func TestConcurrentSubmissionsCountOnce(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	var wg sync.WaitGroup
	var refusedMu sync.Mutex
	refused := 0
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			nonce, _ := newNonce()
			_, err := s.SubmitAssessment(ctx, goal, SubmitInput{SetID: "sql-practice-2-a", Nonce: nonce, Answers: answers(t, "sql-practice-2-a", 3)})
			var inputErr *InputError
			switch {
			case errors.As(err, &inputErr): // the first pass closed the check
				refusedMu.Lock()
				refused++
				refusedMu.Unlock()
			case err != nil:
				t.Errorf("submit: %v", err)
			}
		}()
	}
	wg.Wait()

	attempts, _ := st.Attempts(ctx, pid)
	counted := 0
	for _, a := range attempts {
		if a.Counted {
			counted++
		}
	}
	comp, _ := st.Competency(ctx, pid)
	state := comp.State("px:92", learning.Practice)
	if len(attempts) != 1 || counted != 1 || refused != 7 || state.Supported != 2 {
		t.Errorf("attempts %d, counted %d, refused %d, supported %d", len(attempts), counted, refused, state.Supported)
	}
	if plans, _ := st.Plans(ctx, goal); len(plans) != 2 {
		t.Errorf("%d path versions: only the first submission changes the path", len(plans))
	}
}

func TestInvalidSubmissionsRecordNothing(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)
	_, otherGoal := sqlGoal(t, s, false)

	good := answers(t, "sql-practice-2-a", 3)
	partial := map[string]string{"q1": good["q1"], "q2": good["q2"]}
	badOption := map[string]string{"q1": good["q1"], "q2": good["q2"], "q3": "z"}
	foreign := map[string]string{"q1": good["q1"], "q2": good["q2"], "q3": good["q3"], "other": "a"}
	nonce := func() string { n, _ := newNonce(); return n }

	for name, in := range map[string]SubmitInput{
		"unanswered":      {SetID: "sql-practice-2-a", Nonce: nonce(), Answers: partial},
		"bad option":      {SetID: "sql-practice-2-a", Nonce: nonce(), Answers: badOption},
		"foreign answer":  {SetID: "sql-practice-2-a", Nonce: nonce(), Answers: foreign},
		"unknown set":     {SetID: "no-such-set", Nonce: nonce(), Answers: good},
		"no nonce":        {SetID: "sql-practice-2-a", Nonce: "", Answers: good},
		"skill not asked": {SetID: "python-practice-2-a", Nonce: nonce(), Answers: answers(t, "python-practice-2-a", 3)},
	} {
		var inputErr *InputError
		if _, err := s.SubmitAssessment(ctx, goal, in); !errors.As(err, &inputErr) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := s.SubmitAssessment(ctx, goal, SubmitInput{SetID: "sql-practice-2-a", Nonce: nonce(), Answers: partial}); !errors.Is(err, ErrIncomplete) {
		t.Errorf("an unanswered question must be reported as incomplete: %v", err)
	}
	if attempts, _ := st.Attempts(ctx, pid); len(attempts) != 0 {
		t.Errorf("%d attempts recorded for invalid submissions", len(attempts))
	}
	if log, _ := st.Evidence(ctx, pid); len(evidenceOfKind(log, learning.Pass))+len(evidenceOfKind(log, learning.Fail))+len(evidenceOfKind(log, learning.Mixed)) != 0 {
		t.Errorf("invalid submissions produced evidence: %+v", log)
	}

	// An attempt belongs to the goal it was taken for.
	a := submit(t, s, goal, "sql-practice-2-a", 3)
	if _, err := s.Result(ctx, otherGoal, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("reading an attempt through another goal: %v", err)
	}
}

func TestUnsupportedAssessmentIsStatedHonestly(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	if err := s.SetClaim(ctx, pid, "Pandas", 0, 2); err != nil {
		t.Fatal(err)
	}
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"Pandas": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)

	v, _ := s.Path(ctx, goal)
	var verify *StepView
	for i := range v.Steps {
		if v.Steps[i].Kind == learning.StepVerify {
			verify = &v.Steps[i]
		}
	}
	if verify == nil || verify.Assessments != 0 {
		t.Fatalf("the verification need must stay on the path: %v", stepIDs(v))
	}
	view, err := s.Assessment(ctx, goal, verify.ID, "")
	if err != nil || view.Available || view.Why == "" || len(view.Questions) != 0 {
		t.Fatalf("view = %+v, %v", view, err)
	}
	if !containsAll(view.Why, "no curated assessment", "not verified") {
		t.Errorf("why = %q", view.Why)
	}
	if comp, _ := s.store.Competency(ctx, pid); comp.State("px:173", learning.Practice).Supported != 0 {
		t.Error("nothing may mark an unsupported skill as verified")
	}
}

func TestCompletedWorkSurvivesAnAssessment(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	_, goal := sqlGoal(t, s, false)
	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); err != nil {
		t.Fatal(err)
	}
	a := submit(t, s, goal, "sql-practice-2-a", 3)

	v, _ := s.Path(ctx, goal)
	if len(v.Steps) != 0 || len(v.Ledger) != 1 {
		t.Errorf("steps %v, ledger %+v", stepIDs(v), v.Ledger)
	}
	res, _ := s.Result(ctx, goal, a.ID)
	codes := map[string]bool{}
	for _, c := range res.Changes {
		codes[c.Code] = true
	}
	if !codes["COMPLETED_KEPT"] || !codes["REMOVED_SUPPORTED"] {
		t.Errorf("changes = %+v", res.Changes)
	}
	if res.Before.Label != "Level 2 needed: Learning completed, not assessed" {
		t.Errorf("before = %q: completion is not assessment", res.Before.Label)
	}
}

func TestOtherOpportunitiesAreMarkedOutOfDate(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid, first := sqlGoal(t, s, true)
	second := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, second)

	a := submit(t, s, first, "sql-practice-2-a", 3)
	other, _ := s.Path(ctx, second)
	if !other.Stale || len(other.Preview) == 0 {
		t.Errorf("the other path should be out of date with a preview: %+v", other.Preview)
	}
	res, _ := s.Result(ctx, first, a.ID)
	if len(res.Others) != 1 || res.Others[0].Goal.ID != second {
		t.Errorf("others = %+v", res.Others)
	}
	// Recalculating it is the developer's choice, and gives the consistent answer.
	if changed, err := s.RecalculatePath(ctx, second); err != nil || !changed {
		t.Fatalf("recalculate: %v, %v", changed, err)
	}
	if v, _ := s.Path(ctx, second); len(v.Steps) != 0 || v.Stale {
		t.Errorf("second path: %v stale %v", stepIDs(v), v.Stale)
	}
}

func TestAssessmentWhilePathCannotBeRecompiled(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)

	// The requirements are edited after the path was made, so it cannot be rebuilt.
	v, _ := s.Goal(ctx, goal)
	for _, r := range v.Requirements {
		if r.Name == "SQL" {
			if err := s.UpdateRequirement(ctx, goal, r.ID, decide(learning.Must, 0, 2)); err != nil {
				t.Fatal(err)
			}
		}
	}
	a := submit(t, s, goal, "sql-practice-2-a", 3)
	if a.SeqAfter != a.SeqBefore {
		t.Errorf("no path may be saved from an unconfirmed edit: %+v", a)
	}
	if log, _ := st.Evidence(ctx, pid); len(evidenceOfKind(log, learning.Pass)) != 1 {
		t.Error("the evidence is about the profile and must still be recorded")
	}
	res, _ := s.Result(ctx, goal, a.ID)
	if res.Changed || res.PathNote == "" {
		t.Errorf("the page must say why the path was not updated: %+v", res.PathNote)
	}
}

func TestPendingChangesGetTheirOwnVersionBeforeAnAssessment(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)
	// A claim for another requirement changes the inputs but is not recalculated.
	if err := s.SetClaim(ctx, pid, "SQL", 1, 2); err != nil {
		t.Fatal(err)
	}
	a := submit(t, s, goal, "sql-practice-2-a", 3)
	plans, _ := st.Plans(ctx, goal)
	if a.SeqAfter != a.SeqBefore+1 && a.SeqAfter != a.SeqBefore+2 {
		t.Fatalf("attempt = %+v, %d versions", a, len(plans))
	}
	if v, _ := s.Path(ctx, goal); v.Stale {
		t.Error("the path should be current after an assessment")
	}
}

func TestAttemptsSurviveARestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	open := func() (*Service, *store.Store) {
		st, err := store.Open(ctx, dir+"/app.db")
		if err != nil {
			t.Fatal(err)
		}
		s, _ := newService(t, nil)
		s.store = st
		return s, st
	}
	s, st := open()
	pid, goal := sqlGoal(t, s, true)
	a := submit(t, s, goal, "sql-practice-2-a", 3)
	_ = st.Close()

	s, st = open()
	t.Cleanup(func() { _ = st.Close() })
	got, err := st.Attempt(ctx, a.ID)
	if err != nil || got.ProbeSet != "sql-practice-2-a" || got.Outcome != learning.OutcomePass || len(got.Answers) != 3 || got.Evidence != a.Evidence {
		t.Fatalf("after restart: %+v, %v", got, err)
	}
	if view, err := s.Profile(ctx, pid); err != nil || len(view.Taken) != 1 || view.Taken[0].Title == "" {
		t.Errorf("profile history: %+v, %v", view.Taken, err)
	}
}

// M7 review R3: after a failure the check becomes learning, so the result page
// must not offer sets for a check that is no longer there.
func TestResultOffersAnotherSetOnlyWhileTheCheckIsOpen(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	_, goal := sqlGoal(t, s, true)
	failed := submit(t, s, goal, "sql-practice-2-a", 1)
	res, err := s.Result(ctx, goal, failed.ID)
	if err != nil || !res.CheckClosed || len(res.OtherSets) != 0 {
		t.Fatalf("after a failure: closed %v, offered %d, %v", res.CheckClosed, len(res.OtherSets), err)
	}
	if err := s.CompleteStep(ctx, goal, "learn:px:92:practice"); err != nil {
		t.Fatal(err)
	}
	res, _ = s.Result(ctx, goal, failed.ID)
	if res.CheckClosed || len(res.OtherSets) == 0 {
		t.Errorf("after the learning: closed %v, offered %d", res.CheckClosed, len(res.OtherSets))
	}
	for _, o := range res.OtherSets {
		if o.ID == "sql-practice-2-a" {
			t.Error("the set already taken is offered again")
		}
	}
}
