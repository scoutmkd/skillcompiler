package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Regression tests for the defects found by the independent audit of a2d9080
// (M8C) and its revalidation of df7c07e (M8D). Each test names its finding.
// Every model here is a scripted stand-in.

func inputError(t *testing.T, err error, want string) {
	t.Helper()
	var ie *InputError
	if !errors.As(err, &ie) || !strings.Contains(ie.Message, want) {
		t.Fatalf("want an input error about %q, got %v", want, err)
	}
}

func evidenceCount(t *testing.T, s *Service, profile int64) int {
	t.Helper()
	log, err := s.store.Evidence(context.Background(), profile)
	if err != nil {
		t.Fatal(err)
	}
	return len(log)
}

func pathView(t *testing.T, s *Service, goal int64) PathView {
	t.Helper()
	v, err := s.Path(context.Background(), goal)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func stepView(t *testing.T, v PathView, id string) StepView {
	t.Helper()
	for _, s := range v.Steps {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("step %s not on the path: %v", id, stepIDs(v))
	return StepView{}
}

const (
	sqlLearn = "learn:px:92:practice"
	pgLearn  = "learn:px:14:practice"
)

// G-01, through the service: the deadline projection and its requirement
// counterfactual count only the mandatory part of a shared prerequisite.
func TestDeadlineCountsOnlyTheMandatoryPartOfASharedPrerequisite(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"PostgreSQL": decide(learning.Must, 0, 2), "SQL": decide(learning.Nice, 0, 3)})
	recalculate(t, s, goal)
	if err := s.SetDeadline(ctx, goal, "2026-12-20", today); err != nil { // 14 days at 300 min/week
		t.Fatal(err)
	}
	v, err := s.Deadline(ctx, goal, today)
	if err != nil || !v.Shown {
		t.Fatalf("projection: %v %v", v.Shown, err)
	}

	// The expected figures come from the effort table, not from the code under test.
	pg := stepView(t, pathView(t, s, goal), pgLearn)
	if len(pg.Prereqs) != 1 || pg.Prereqs[0].Name != "SQL" {
		t.Fatalf("fixture needs PostgreSQL to require SQL: %+v", pg.Prereqs)
	}
	sqlPart := learning.EffortMinutes(learning.Practice, 0, pg.Prereqs[0].Level, s.tax.EffortPercent("px:92"))
	sqlWhole := learning.EffortMinutes(learning.Practice, 0, 3, s.tax.EffortPercent("px:92"))
	pr := v.Projection
	if pr.Mandatory.Base != pg.Minutes+sqlPart || pr.Desirable.Base != sqlWhole-sqlPart || pr.Total.Base != pg.Minutes+sqlWhole {
		t.Errorf("mandatory %+v, desirable %+v, total %+v; want %d, %d", pr.Mandatory, pr.Desirable, pr.Total, pg.Minutes+sqlPart, sqlWhole-sqlPart)
	}
	if pr.Mandatory.Low+pr.Desirable.Low != pr.Total.Low || pr.Mandatory.High+pr.Desirable.High != pr.Total.High {
		t.Errorf("parts %+v + %+v do not add up to %+v", pr.Mandatory, pr.Desirable, pr.Total)
	}

	// Making PostgreSQL desirable removes all mandatory work, SQL's part included.
	var found bool
	for _, h := range v.Hypo {
		if h.Unit.Name == "PostgreSQL" {
			found = true
			if h.Simulated.Mandatory.Base != 0 || h.Difference != pr.Mandatory.Base {
				t.Errorf("PostgreSQL as desirable: %+v, difference %d", h.Simulated.Mandatory, h.Difference)
			}
		}
	}
	if !found {
		t.Errorf("no PostgreSQL counterfactual: %+v", v.Hypo)
	}
}

// G-04: a check whose every assessment has been taken already cannot be closed,
// and the deadline projection says so instead of treating it as plain work.
func TestADeadlineFlagsACheckWithNoAssessmentLeft(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	_, goal := sqlGoal(t, s, true)
	if err := s.SetDeadline(ctx, goal, "2027-12-01", today); err != nil { // ample time
		t.Fatal(err)
	}
	const check = "verify:px:92:practice"
	sets := assess.Default().For("px:92", learning.Practice, learning.LevelWorking)
	if len(sets) != 2 {
		t.Fatalf("fixture expects two SQL practice level 2 sets, found %d", len(sets))
	}
	// Fail each set in turn, finishing the remedial learning after each, so
	// the check comes back with one set fewer left.
	for i, set := range sets {
		v, err := s.Deadline(ctx, goal, today)
		if err != nil {
			t.Fatal(err)
		}
		if len(v.Projection.Limits) != 0 {
			t.Fatalf("round %d: a check with a set left is flagged: %v", i, v.Projection.Limits)
		}
		submit(t, s, goal, set.ID, 0)
		p := pathView(t, s, goal)
		if err := s.CompleteStepAt(ctx, goal, p.Snapshot.Seq, sqlLearn); err != nil {
			t.Fatal(err)
		}
		if _, found := pathView(t, s, goal).Snapshot.Plan.Step(check); !found {
			t.Fatalf("round %d: no check after re-learning", i)
		}
	}
	v, err := s.Deadline(ctx, goal, today)
	if err != nil {
		t.Fatal(err)
	}
	pr := v.Projection
	if len(pr.Limits) != 1 || !strings.Contains(pr.Limits[0], "SQL (practice)") || pr.Label == learning.LabelFits {
		t.Errorf("label %q, limits %v", pr.Label, pr.Limits)
	}
}

// G-08: a required or nice-to-have requirement with no target level cannot be
// confirmed, because it would silently add no work.
func TestARequirementWithNoTargetLevelCannotBeConfirmed(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindJob, "Fictional role", "Fictional role needing SQL and Python.")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := s.Goal(ctx, goal)
	for _, r := range v.Requirements {
		j := decide(learning.Must, 0, 2)
		if r.Name == "Python" {
			j = decide(learning.Nice, 0, 0)
		}
		if err := s.UpdateRequirement(ctx, goal, r.ID, j); err != nil {
			t.Fatal(err)
		}
	}
	if v, _ := s.Goal(ctx, goal); !strings.Contains(v.Blocker, "level 0 for both") {
		t.Errorf("blocker = %q", v.Blocker)
	}
	inputError(t, s.ConfirmRequirements(ctx, goal), "level 0 for both")
	if v, _ := s.Goal(ctx, goal); v.Goal.Confirmed {
		t.Fatal("confirmed anyway")
	}
	for _, r := range v.Requirements {
		if r.Name == "Python" {
			if err := s.UpdateRequirement(ctx, goal, r.ID, decide(learning.NotRequired, 0, 0)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ConfirmRequirements(ctx, goal); err != nil {
		t.Fatal(err)
	}
}

// G-02: a dependent step cannot be marked done while its prerequisite still
// needs learning; the refusal writes nothing.
func TestCompletionWaitsForUnfinishedPrerequisites(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"PostgreSQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)

	v := pathView(t, s, goal)
	if pg := stepView(t, v, pgLearn); !strings.Contains(pg.Blocked, "SQL at level") {
		t.Errorf("the page must not offer the dependent step as completable: %+v", pg)
	}
	if sq := stepView(t, v, sqlLearn); sq.Blocked != "" || !sq.Next {
		t.Errorf("the prerequisite is the next step: %+v", sq)
	}
	seq, before := v.Snapshot.Seq, evidenceCount(t, s, pid)
	inputError(t, s.CompleteStepAt(ctx, goal, seq, pgLearn), "still needs learning first")
	inputError(t, s.CompleteStep(ctx, goal, pgLearn), "still needs learning first")
	if evidenceCount(t, s, pid) != before || latestSeq(t, st, goal) != seq {
		t.Fatal("a refused completion wrote evidence or a path version")
	}

	// Once the prerequisite is done, the dependent step can be.
	if err := s.CompleteStepAt(ctx, goal, seq, sqlLearn); err != nil {
		t.Fatal(err)
	}
	v = pathView(t, s, goal)
	if pg := stepView(t, v, pgLearn); pg.Blocked != "" {
		t.Errorf("still blocked after the prerequisite: %+v", pg)
	}
	if err := s.CompleteStepAt(ctx, goal, v.Snapshot.Seq, pgLearn); err != nil {
		t.Fatal(err)
	}
	if evidenceCount(t, s, pid) != before+2 {
		t.Errorf("evidence: %d, want %d", evidenceCount(t, s, pid), before+2)
	}
}

// G-02: evidence added since the page was shown counts. A claim covering the
// prerequisite unblocks the dependent step even before recalculating.
func TestAnInterveningClaimUnblocksADependentStep(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"PostgreSQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)
	seq := pathView(t, s, goal).Snapshot.Seq

	if err := s.SetClaim(ctx, pid, "SQL", 0, 2); err != nil {
		t.Fatal(err)
	}
	before := evidenceCount(t, s, pid)
	if err := s.CompleteStepAt(ctx, goal, seq, pgLearn); err != nil {
		t.Fatalf("a covered prerequisite must not block: %v", err)
	}
	if evidenceCount(t, s, pid) != before+1 {
		t.Error("completion not recorded")
	}
}

// G-02: steps that do not depend on each other can be done in any order.
func TestIndependentStepsCanBeCompletedInAnyOrder(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2), "Python": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)
	v := pathView(t, s, goal)
	last := v.Steps[len(v.Steps)-1]
	if last.Kind != learning.StepLearn || last.Blocked != "" || last.Next {
		t.Fatalf("fixture needs an independent later step: %+v", last)
	}
	if err := s.CompleteStepAt(ctx, goal, v.Snapshot.Seq, last.ID); err != nil {
		t.Fatal(err)
	}
}

// G-03: a completion form names the path version it showed. A form from an
// older version, a replayed form and a form naming no version are refused.
func TestACompletionFormFromAnOlderPathVersionIsRefused(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	recalculate(t, s, goal)
	old := latestSeq(t, st, goal)

	// In another tab the target is raised to 3 and the path recalculated.
	gv, err := s.Goal(ctx, goal)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range gv.Requirements {
		if r.Name == "SQL" {
			if err := s.UpdateRequirement(ctx, goal, r.ID, decide(learning.Must, 0, 3)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ConfirmRequirements(ctx, goal); err != nil {
		t.Fatal(err)
	}
	recalculate(t, s, goal)
	now := latestSeq(t, st, goal)
	if now == old {
		t.Fatal("fixture needs a new path version")
	}

	before := evidenceCount(t, s, pid)
	inputError(t, s.CompleteStepAt(ctx, goal, old, sqlLearn), "changed since this page was loaded")
	inputError(t, s.CompleteStepAt(ctx, goal, 0, sqlLearn), "changed since this page was loaded")
	if evidenceCount(t, s, pid) != before || latestSeq(t, st, goal) != now {
		t.Fatal("a refused completion wrote evidence or a path version")
	}

	// The current form records the level it showed.
	if err := s.CompleteStepAt(ctx, goal, now, sqlLearn); err != nil {
		t.Fatal(err)
	}
	log, _ := st.Evidence(ctx, pid)
	if done := log[len(log)-1]; done.Kind != learning.Completion || done.Level != 3 {
		t.Errorf("completion = %+v", done)
	}
	// Sending the same form again is refused and writes nothing.
	after := evidenceCount(t, s, pid)
	inputError(t, s.CompleteStepAt(ctx, goal, now, sqlLearn), "changed since this page was loaded")
	if evidenceCount(t, s, pid) != after {
		t.Error("a replayed completion wrote evidence")
	}
}

// gatedModel answers extraction calls in the order the test releases them.
type gatedModel struct {
	mu      sync.Mutex
	n       int
	started []chan struct{}
	release []chan struct{}
	results []func() (llm.Extraction, error)
}

func newGatedModel(results ...func() (llm.Extraction, error)) *gatedModel {
	m := &gatedModel{results: results}
	for range results {
		m.started = append(m.started, make(chan struct{}))
		m.release = append(m.release, make(chan struct{}))
	}
	return m
}

func (m *gatedModel) Model() string { return "gated-fixture" }

func (m *gatedModel) ExtractRequirements(context.Context, learning.GoalKind, string, []taxonomy.Skill) (llm.Extraction, error) {
	m.mu.Lock()
	i := m.n
	m.n++
	m.mu.Unlock()
	close(m.started[i])
	<-m.release[i]
	return m.results[i]()
}

func succeeds(e llm.Extraction) func() (llm.Extraction, error) {
	return func() (llm.Extraction, error) { return e, nil }
}

func fails() (llm.Extraction, error) { return llm.Extraction{}, llm.ErrUnavailable }

func onePython() llm.Extraction {
	return llm.Extraction{Candidates: []learning.Candidate{{
		SkillID: "px:75", Practice: 2, Importance: "must", Origin: "inferred",
	}}}
}

func names(t *testing.T, s *Service, goal int64) string {
	t.Helper()
	v, err := s.Goal(context.Background(), goal)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range v.Requirements {
		out = append(out, r.Name)
	}
	return strings.Join(out, ",")
}

// L-02: two overlapping extractions of one goal, finishing in either order. The
// first call (creating the goal) fails, so both start from keyword matches.
func TestOverlappingExtractionsKeepTheNewestLiveResult(t *testing.T) {
	cases := []struct {
		name         string
		older, newer func() (llm.Extraction, error)
		olderFirst   bool
		source       learning.Source
		reqs, note   string
	}{
		{"newer success, then older failure", fails, succeeds(oneSQL()), false, learning.SourceLive, "SQL", ""},
		{"older failure, then newer success", fails, succeeds(oneSQL()), true, learning.SourceLive, "SQL", ""},
		{"newer success, then older success", succeeds(onePython()), succeeds(oneSQL()), false, learning.SourceLive, "SQL", ""},
		{"older success, then newer success", succeeds(onePython()), succeeds(oneSQL()), true, learning.SourceLive, "SQL", ""},
		{"older success, then newer failure", succeeds(oneSQL()), fails, true, learning.SourceLive, "SQL", "earlier results are unchanged"},
		{"newer failure, then older success", succeeds(oneSQL()), fails, false, learning.SourceLive, "SQL", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newGatedModel(fails, tc.older, tc.newer)
			close(m.release[0])
			s, _ := newService(t, m)
			ctx := context.Background()
			goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "A role needing strong SQL and Python.")
			if err != nil {
				t.Fatal(err)
			}
			older, newer := make(chan error, 1), make(chan error, 1)
			go func() { older <- s.Extract(ctx, goal) }()
			<-m.started[1]
			go func() { newer <- s.Extract(ctx, goal) }()
			<-m.started[2]

			first, second := 2, 1
			firstDone, secondDone := newer, older
			if tc.olderFirst {
				first, second, firstDone, secondDone = 1, 2, older, newer
			}
			close(m.release[first])
			if err := <-firstDone; err != nil {
				t.Fatal(err)
			}
			close(m.release[second])
			if err := <-secondDone; err != nil {
				t.Fatal(err)
			}

			v, err := s.Goal(ctx, goal)
			if err != nil {
				t.Fatal(err)
			}
			if v.Goal.Source != tc.source || names(t, s, goal) != tc.reqs || !strings.Contains(v.Goal.Note, tc.note) {
				t.Errorf("source %s, requirements %q, note %q", v.Goal.Source, names(t, s, goal), v.Goal.Note)
			}
			if v.Goal.Text != "A role needing strong SQL and Python." {
				t.Error("the goal text must be kept")
			}
		})
	}
}

// L-02: a requirement the developer reviewed survives every extraction.
func TestExtractionKeepsReviewedRequirements(t *testing.T) {
	m := newGatedModel(fails, succeeds(onePython()))
	close(m.release[0])
	close(m.release[1])
	s, _ := newService(t, m)
	ctx := context.Background()
	goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "A role needing strong SQL.")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddRequirement(ctx, goal, "Docker", decide(learning.Nice, 1, 1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Extract(ctx, goal); err != nil {
		t.Fatal(err)
	}
	if got := names(t, s, goal); !strings.Contains(got, "Docker") || !strings.Contains(got, "Python") {
		t.Errorf("requirements after the retry: %s", got)
	}
}

// G-09: after the developer reviews a member of group 1, a retry that numbers
// an unrelated pair of alternatives 1 as well does not merge them into it.
func TestARetryDoesNotMergeUnrelatedAlternatives(t *testing.T) {
	pair := func(a, b string) llm.Extraction {
		return llm.Extraction{Candidates: []learning.Candidate{
			{SkillID: a, Practice: 2, Importance: "must", Origin: "inferred", AltGroup: 1},
			{SkillID: b, Practice: 2, Importance: "must", Origin: "inferred", AltGroup: 1},
		}}
	}
	m := newGatedModel(succeeds(pair("px:56", "px:52")), succeeds(pair("px:92", "px:75"))) // Java or Go; then SQL or Python
	close(m.release[0])
	close(m.release[1])
	s, _ := newService(t, m)
	ctx := context.Background()
	goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "Java or Go; SQL or Python.")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := s.Goal(ctx, goal)
	for _, r := range v.Requirements {
		if r.Name == "Java" {
			if err := s.UpdateRequirement(ctx, goal, r.ID, decide(learning.Must, 0, 2)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.Extract(ctx, goal); err != nil {
		t.Fatal(err)
	}
	v, _ = s.Goal(ctx, goal)
	if g := v.Groups[1]; len(g) != 1 || g[0] != "Java" {
		t.Errorf("group 1 = %v; all groups %v", g, v.Groups)
	}
	if g := v.Groups[2]; len(g) != 2 {
		t.Errorf("the new pair must form a group of its own: %v", v.Groups)
	}
}

// L-05: a live reply with no requirements never relabels kept rows as live.
func TestAnEmptyLiveRetryKeepsTheLabelOfTheRowsShown(t *testing.T) {
	ctx := context.Background()
	t.Run("after keyword matches", func(t *testing.T) {
		m := newGatedModel(fails, succeeds(llm.Extraction{}))
		close(m.release[0])
		close(m.release[1])
		s, _ := newService(t, m)
		goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "A role needing strong SQL.")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Extract(ctx, goal); err != nil {
			t.Fatal(err)
		}
		v, _ := s.Goal(ctx, goal)
		if v.Goal.Source != learning.SourceFallback || names(t, s, goal) != "SQL" || !strings.Contains(v.Goal.Note, "still keyword matches") {
			t.Errorf("source %s, requirements %q, note %q", v.Goal.Source, names(t, s, goal), v.Goal.Note)
		}
	})
	t.Run("after a live result", func(t *testing.T) {
		m := newGatedModel(succeeds(oneSQL()), succeeds(llm.Extraction{}))
		close(m.release[0])
		close(m.release[1])
		s, _ := newService(t, m)
		goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "A role needing strong SQL.")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Extract(ctx, goal); err != nil {
			t.Fatal(err)
		}
		v, _ := s.Goal(ctx, goal)
		if v.Goal.Source != learning.SourceLive || names(t, s, goal) != "SQL" || !strings.Contains(v.Goal.Note, "earlier results are unchanged") {
			t.Errorf("source %s, requirements %q, note %q", v.Goal.Source, names(t, s, goal), v.Goal.Note)
		}
	})
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// L-01, the native counterpart of the audit's schema_gap case: the same reply,
// missing required fields and carrying unexpected ones, sent through the real
// client. It must be refused locally and fall back openly.
func TestAReplyBreakingTheExtractionSchemaFallsBack(t *testing.T) {
	const reply = `{"requirements":[{"skill_id":"px:92","practice_level":2,"importance":"must","origin":"explicit","quote":"Fictional SQL","extra":true}],"extra":true}`
	quoted, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	c := llm.New(llm.Config{APIKey: "synthetic-only", BaseURL: "http://127.0.0.1:1", Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		_ = r.Body.Close()
		body := `{"choices":[{"finish_reason":"stop","message":{"content":` + string(quoted) + `}}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	s, st := newService(t, c)
	ctx := context.Background()
	goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "Fictional SQL or Python; Python is not required.")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := s.Goal(ctx, goal)
	if calls != 1 || v.Goal.Source != learning.SourceFallback || strings.Join(outcomes(t, st), ",") != "invalid_response" {
		t.Fatalf("calls %d, source %s, outcomes %v", calls, v.Goal.Source, outcomes(t, st))
	}
	for _, r := range v.Requirements {
		if r.Importance != learning.Unconfirmed {
			t.Errorf("a fallback row was decided: %+v", r)
		}
	}
	if v.Goal.Confirmed || v.Goal.Text == "" {
		t.Error("the goal must be kept and unconfirmed")
	}
}

// G-01b (M8D): Kubernetes needs Docker concept 2, and an inconclusive check puts
// a Docker check on the path. A nice-to-have Docker concept 3, whose only
// assessment has been used, must not take the check over: the required check
// stays at level 2, can be taken from the path, and the deadline still fits.
func TestADesirableLevelDoesNotTakeOverARequiredCheck(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	profile := profileFor(t, s)
	if err := s.SetClaim(ctx, profile, "Docker", 3, 0); err != nil {
		t.Fatal(err)
	}
	goal := confirmedGoalText(t, s, profile, "Fictional platform role with Kubernetes and Docker.", map[string]Judgement{
		"Kubernetes": decide(learning.Must, 1, 0), "Docker": decide(learning.Nice, 3, 0),
	})
	docker, _ := s.tax.Resolve("Docker")
	for _, ref := range []string{"docker-concept-2-a", "docker-concept-3-a"} {
		set, ok := s.bank.Set(ref)
		if !ok {
			t.Fatalf("no set %s", ref)
		}
		if _, err := st.AppendEvidence(ctx, learning.Evidence{Profile: profile, Skill: docker.ID, Name: "Docker", Aspect: learning.Concept,
			Level: set.Level, Kind: learning.Mixed, Ref: ref, At: today, Goal: goal}); err != nil {
			t.Fatal(err)
		}
	}
	recalculate(t, s, goal)
	if err := s.SetDeadline(ctx, goal, "2027-06-01", today); err != nil {
		t.Fatal(err)
	}

	id := "verify:" + string(docker.ID) + ":concept"
	path, err := s.Path(ctx, goal)
	if err != nil || path.Snapshot == nil {
		t.Fatalf("path: %v", err)
	}
	check, ok := path.Snapshot.Plan.Step(id)
	if !ok || !check.Must || check.Target != 2 {
		t.Fatalf("check = %+v (%v)", check, stepIDs(path))
	}
	view, err := s.Assessment(ctx, goal, id, "")
	if err != nil || !view.Available || view.Set.Level != 2 || view.Repeat {
		t.Fatalf("the required check cannot be taken: set %s level %d repeat %v err %v", view.Set.ID, view.Set.Level, view.Repeat, err)
	}
	d, err := s.Deadline(ctx, goal, today)
	if err != nil || !d.Shown || d.Projection.Label != learning.LabelFits || len(d.Projection.Limits) != 0 {
		t.Fatalf("deadline: shown %v label %q limits %v err %v", d.Shown, d.Projection.Label, d.Projection.Limits, err)
	}
}

// R-01: the model can echo the user's text into a malformed field. The local
// warning names the outcome and the field, never the value.
func TestAMalformedReplyValueIsNotLogged(t *testing.T) {
	const sentinel = "17307264150216119949038881531"
	reply := `{"requirements":[{"skill_id":"px:92","name":"SQL","concept_level":0,"practice_level":` + sentinel +
		`,"importance":"must","origin":"explicit","quote":"Fictional SQL","alt_group":0}]}`
	quoted, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	c := llm.New(llm.Config{APIKey: "synthetic-only", BaseURL: "http://127.0.0.1:1", Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		_ = r.Body.Close()
		body := `{"choices":[{"finish_reason":"stop","message":{"content":` + string(quoted) + `}}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	s, _ := newService(t, c)
	var logged bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&logged, nil))
	ctx := context.Background()
	goal, err := s.CreateGoal(ctx, profileFor(t, s), learning.KindProject, "Fictional", "Fictional SQL. Reference "+sentinel+".")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := s.Goal(ctx, goal)
	if v.Goal.Source != learning.SourceFallback {
		t.Fatalf("source %s", v.Goal.Source)
	}
	out := logged.String()
	if strings.Contains(out, sentinel[:8]) || strings.Contains(v.Goal.Note, sentinel[:8]) {
		t.Fatalf("a value from the reply was logged or shown:\n%s", out)
	}
	if !strings.Contains(out, "outcome=invalid_response") || !strings.Contains(out, "practice_level") {
		t.Errorf("the warning lost its diagnosis:\n%s", out)
	}
}

// L-03: however submissions of one written form interleave, the model is asked
// once and every result is the same attempt.
func TestOneWrittenFormReachesTheModelOnce(t *testing.T) {
	ctx := context.Background()
	gate := make(chan struct{})
	s, st, m, pid, goal := writtenWorld(t, func(context.Context, assess.WrittenSet, string) (assess.Judgement, error) {
		<-gate
		return reading(true, true, true), nil
	})
	nonce, err := newNonce()
	if err != nil {
		t.Fatal(err)
	}
	in := WrittenInput{SetID: writtenSet, Nonce: nonce, Answer: goodAnswer}

	// The first submission is with the model; the others arrive meanwhile.
	first := make(chan learning.Attempt, 1)
	go func() {
		a, err := s.SubmitWritten(ctx, goal, in)
		if err != nil {
			t.Error(err)
		}
		first <- a
	}()
	for m.callCount() == 0 {
		runtime.Gosched()
	}
	for range 4 {
		_, err := s.SubmitWritten(ctx, goal, in)
		inputError(t, err, "already being judged")
	}
	close(gate)
	a := <-first

	// Once it is saved, the same form returns it without a model call.
	again, err := s.SubmitWritten(ctx, goal, in)
	if err != nil || again.ID != a.ID {
		t.Fatalf("replay: %v %v", again.ID, err)
	}
	attempts, _ := st.Attempts(ctx, pid)
	if m.callCount() != 1 || len(attempts) != 1 || !a.Counted {
		t.Errorf("model calls %d, attempts %d, counted %v", m.callCount(), len(attempts), a.Counted)
	}
}

// L-03, the handoff the audit described: one submission has looked for a saved
// attempt and found none, and pauses there; a second submission of the same
// form runs meanwhile. Whichever way it goes, only one of them asks the model.
func TestASubmissionPausedAfterTheLookupDoesNotCallTheModelAgain(t *testing.T) {
	ctx := context.Background()
	s, st, m, pid, goal := writtenWorld(t, always(reading(true, true, true)))
	nonce, err := newNonce()
	if err != nil {
		t.Fatal(err)
	}
	in := WrittenInput{SetID: writtenSet, Nonce: nonce, Answer: goodAnswer}

	paused, resume := make(chan struct{}), make(chan struct{})
	var pausedOnce atomic.Bool // only the first submission to get here pauses
	testHookAfterLookup = func() {
		if pausedOnce.CompareAndSwap(false, true) {
			close(paused)
			<-resume
		}
	}
	t.Cleanup(func() { testHookAfterLookup = func() {} })

	first := make(chan learning.Attempt, 1)
	go func() {
		a, err := s.SubmitWritten(ctx, goal, in)
		if err != nil {
			t.Error(err)
		}
		first <- a
	}()
	<-paused
	second, err := s.SubmitWritten(ctx, goal, in) // runs to the end while the first waits
	close(resume)
	a := <-first

	attempts, _ := st.Attempts(ctx, pid)
	if m.callCount() != 1 || len(attempts) != 1 || a.ID != attempts[0].ID || (err == nil && second.ID != a.ID) {
		t.Errorf("model calls %d, attempts %d, results %d/%d (%v)", m.callCount(), len(attempts), a.ID, second.ID, err)
	}
}

// L-03: many submissions racing with no pause anywhere. Repeated, because the
// interleaving that used to cost a second call depended on timing.
func TestRacingSubmissionsOfOneWrittenFormMakeOneModelCall(t *testing.T) {
	ctx := context.Background()
	for round := range 20 {
		s, st, m, pid, goal := writtenWorld(t, always(reading(true, true, true)))
		nonce, err := newNonce()
		if err != nil {
			t.Fatal(err)
		}
		in := WrittenInput{SetID: writtenSet, Nonce: nonce, Answer: goodAnswer}
		var wg sync.WaitGroup
		ids := make(chan int64, 8)
		for range 8 {
			wg.Go(func() {
				if a, err := s.SubmitWritten(ctx, goal, in); err == nil {
					ids <- a.ID
				}
			})
		}
		wg.Wait()
		close(ids)
		for id := range ids {
			if attempts, _ := st.Attempts(ctx, pid); len(attempts) != 1 || id != attempts[0].ID {
				t.Fatalf("round %d: result %d, attempts %v", round, id, attempts)
			}
		}
		if m.callCount() != 1 {
			t.Fatalf("round %d: %d model calls", round, m.callCount())
		}
		if comp, _ := st.Competency(ctx, pid); comp.State("px:92", learning.Practice).Supported != 2 {
			t.Fatalf("round %d: evidence counted wrongly", round)
		}
	}
}

// A-03: a keyed form shown for another version of its set is refused before
// anything is stored; a form already saved still returns its attempt.
func TestAKeyedFormForAnotherSetVersionIsRefused(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)
	v, err := s.Assessment(ctx, goal, "verify:px:92:practice", "sql-practice-2-a")
	if err != nil {
		t.Fatal(err)
	}
	in := SubmitInput{StepID: v.Step.ID, SetID: v.Set.ID, Nonce: v.Nonce, Answers: answers(t, v.Set.ID, 3), Version: v.Set.Version + 1}
	before, seq := evidenceCount(t, s, pid), latestSeq(t, st, goal)
	_, err = s.SubmitAssessment(ctx, goal, in)
	inputError(t, err, "were updated after you opened them")
	in.Version = -1 // a form that names no version
	_, err = s.SubmitAssessment(ctx, goal, in)
	inputError(t, err, "were updated after you opened them")
	if attempts, _ := st.Attempts(ctx, pid); len(attempts) != 0 || evidenceCount(t, s, pid) != before || latestSeq(t, st, goal) != seq {
		t.Fatal("a refused form stored something")
	}

	in.Version = v.Set.Version
	a, err := s.SubmitAssessment(ctx, goal, in)
	if err != nil || a.Version != v.Set.Version {
		t.Fatalf("current form: %+v %v", a, err)
	}
	in.Version = -1
	if replay, err := s.SubmitAssessment(ctx, goal, in); err != nil || replay.ID != a.ID {
		t.Errorf("a saved form must still return its attempt: %v %v", replay.ID, err)
	}
}

// A-03: the same for a written form, which is refused before the model is asked.
func TestAWrittenFormForAnotherRubricVersionIsRefused(t *testing.T) {
	ctx := context.Background()
	s, st, m, pid, goal := writtenWorld(t, always(reading(true, true, true)))
	set, _ := assess.Default().Written(writtenSet)
	nonce, err := newNonce()
	if err != nil {
		t.Fatal(err)
	}
	in := WrittenInput{SetID: writtenSet, Nonce: nonce, Answer: goodAnswer, Version: set.Version + 1}
	_, err = s.SubmitWritten(ctx, goal, in)
	inputError(t, err, "were updated after you opened them")
	if attempts, _ := st.Attempts(ctx, pid); m.callCount() != 0 || len(attempts) != 0 {
		t.Fatal("a refused form reached the model or stored an attempt")
	}

	in.Version = set.Version
	a, err := s.SubmitWritten(ctx, goal, in)
	if err != nil || a.Version != set.Version {
		t.Fatalf("current form: %+v %v", a, err)
	}
	in.Version = set.Version + 1
	if replay, err := s.SubmitWritten(ctx, goal, in); err != nil || replay.ID != a.ID || m.callCount() != 1 {
		t.Errorf("a saved form must return its attempt without a call: %v %v %d", replay.ID, err, m.callCount())
	}
}
