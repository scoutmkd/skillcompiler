package app

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

var today = time.Date(2026, 12, 6, 15, 30, 0, 0, time.UTC) // the time of day must not matter

// saved is everything a what-if must leave alone.
type saved struct {
	goal  learning.Goal
	reqs  any
	log   []learning.Evidence
	plans []learning.Snapshot
}

func snapshot(t *testing.T, s *Service, goal, profile int64) saved {
	t.Helper()
	ctx := context.Background()
	g, err := s.store.Goal(ctx, goal)
	if err != nil {
		t.Fatal(err)
	}
	reqs, err := s.store.Requirements(ctx, goal)
	if err != nil {
		t.Fatal(err)
	}
	log, err := s.store.Evidence(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.store.Plans(ctx, goal)
	if err != nil {
		t.Fatal(err)
	}
	return saved{g, reqs, log, plans}
}

func snapshotMinutes(v PathView) int {
	n := 0
	for _, st := range v.Steps {
		n += st.Minutes
	}
	return n
}

func TestDeadlineCanBeSetChangedAndCleared(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	_, goal := sqlGoal(t, s, true)
	before, _, _ := st.LatestPlan(ctx, goal)

	for _, date := range []string{"2026-12-20", "2027-01-15", ""} {
		if err := s.SetDeadline(ctx, goal, date, today); err != nil {
			t.Fatalf("set %q: %v", date, err)
		}
		if g, _ := st.Goal(ctx, goal); g.Deadline != date {
			t.Errorf("deadline = %q, want %q", g.Deadline, date)
		}
	}
	after, _, _ := st.LatestPlan(ctx, goal)
	if after.Seq != before.Seq || after.Hash != before.Hash {
		t.Error("changing the deadline must not change the saved path")
	}

	for _, bad := range []string{"tomorrow", "2026-13-40", "12/20/2026", "2026-12-20T10:00:00Z"} {
		var in *InputError
		if err := s.SetDeadline(ctx, goal, bad, today); !errors.As(err, &in) {
			t.Errorf("%q: err = %v, want an input error", bad, err)
		}
	}
	var in *InputError
	if err := s.SetDeadline(ctx, goal, "2099-01-01", today); !errors.As(err, &in) || !strings.Contains(in.Error(), "ten years") {
		t.Errorf("far date: %v", err)
	}
	if g, _ := st.Goal(ctx, goal); g.Deadline != "" {
		t.Errorf("a refused date was stored: %q", g.Deadline)
	}
}

func TestDeadlineStatesAreExplicit(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	_, goal := sqlGoal(t, s, true)

	for _, tc := range []struct {
		date  string
		state learning.DeadlineState
	}{
		{"", learning.NoDeadline},
		{"2026-12-01", learning.Expired},
		{"2026-12-06", learning.DueToday},
		{"2026-12-27", learning.Open},
	} {
		if err := s.SetDeadline(ctx, goal, tc.date, today); err != nil {
			t.Fatal(err)
		}
		v, err := s.Deadline(ctx, goal, today)
		if err != nil || !v.Shown {
			t.Fatalf("%q: shown %v, gate %q, err %v", tc.date, v.Shown, v.Gate, err)
		}
		if got := v.Projection.Capacity.State; got != tc.state {
			t.Errorf("%q: state %q, want %q", tc.date, got, tc.state)
		}
		if tc.state == learning.NoDeadline && (v.NeedsHelp || len(v.Unblock) > 0) {
			t.Error("no deadline, so nothing to unblock")
		}
		if (tc.state == learning.Expired || tc.state == learning.DueToday) && v.Projection.Label == learning.LabelFits {
			t.Errorf("%q: no time remains but the plan is said to fit", tc.date)
		}
	}
}

func TestDeadlineIsGatedUntilThePathIsCurrent(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{"SQL": decide(learning.Must, 0, 2)})
	if err := s.SetDeadline(ctx, goal, "2026-12-27", today); err != nil {
		t.Fatal(err)
	}

	v, err := s.Deadline(ctx, goal, today)
	if err != nil || v.Shown || !strings.Contains(v.Gate, "no saved path") {
		t.Fatalf("no path yet: shown %v, gate %q, %v", v.Shown, v.Gate, err)
	}
	recalculate(t, s, goal)
	if v, _ = s.Deadline(ctx, goal, today); !v.Shown || v.Gate != "" {
		t.Fatalf("current path: %+v", v.Gate)
	}

	// A new claim changes the compiled path, so the saved one is stale.
	if err := s.SetClaim(ctx, pid, "SQL", 0, 2); err != nil {
		t.Fatal(err)
	}
	if v, _ = s.Deadline(ctx, goal, today); v.Shown || !strings.Contains(v.Gate, "out of date") {
		t.Errorf("stale path: shown %v, gate %q", v.Shown, v.Gate)
	}

	// Requirements that are not confirmed give no numbers either.
	draft, err := s.CreateGoal(ctx, pid, learning.KindJob, "Draft", "Fictional role needing SQL.")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ = s.Deadline(ctx, draft, today); v.Shown || v.Gate == "" {
		t.Errorf("unconfirmed goal: shown %v, gate %q", v.Shown, v.Gate)
	}
}

func TestDeadlineProjectionMatchesThePathAndCapacity(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	_, goal := sqlGoal(t, s, true) // one check, 5 hours a week
	if err := s.SetDeadline(ctx, goal, "2026-12-20", today); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Deadline(ctx, goal, today)
	pr := v.Projection
	if pr.Capacity.Days != 14 || pr.Capacity.Minutes != 600 {
		t.Fatalf("capacity = %+v, want 14 days and 600 minutes at 300 a week", pr.Capacity)
	}
	if pr.Mandatory.Low > pr.Mandatory.Base || pr.Mandatory.Base > pr.Mandatory.High || pr.Mandatory.Base == 0 {
		t.Errorf("mandatory range = %+v", pr.Mandatory)
	}
	path, _ := s.Path(ctx, goal)
	want := 0
	for _, st := range path.Steps {
		want += st.Minutes
	}
	if pr.Mandatory.Base != want {
		t.Errorf("baseline %d differs from the path's own %d minutes", pr.Mandatory.Base, want)
	}
}

func TestUnblockerOffersTheThreeAlternativesAndNeverCombinesThem(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid, goal := sqlGoal(t, s, false) // nothing claimed: concept and practice work
	// Two days is far less than the learning needs.
	if err := s.SetDeadline(ctx, goal, "2026-12-09", today); err != nil {
		t.Fatal(err)
	}
	pre := snapshot(t, s, goal, pid)

	v, err := s.Deadline(ctx, goal, today)
	if err != nil || !v.Shown {
		t.Fatalf("%v %q", err, v.Gate)
	}
	if !v.NeedsHelp || v.Projection.Shortfall() == 0 || v.Projection.Label != learning.LabelExceeds {
		t.Fatalf("expected a shortfall: label %q, shortfall %d", v.Projection.Label, v.Projection.Shortfall())
	}
	if len(v.Unblock) == 0 {
		t.Fatal("no availability alternatives")
	}
	first := v.Unblock[0]
	if first.Target != "baseline" || !first.MoreTime || first.ExtraWeekly <= 0 || first.ExtraWeekly%learning.WeeklyRounding != 0 {
		t.Errorf("more time = %+v", first)
	}
	if !first.Extend || first.NewDeadline <= "2026-12-09" {
		t.Errorf("later start = %+v", first)
	}
	// The suggested weekly time really does cover the need.
	got, _ := learning.CapacityFor(today, "2026-12-09", first.WeeklyMinutes)
	if got.Minutes < first.Need {
		t.Errorf("%d minutes a week gives %d, need %d", first.WeeklyMinutes, got.Minutes, first.Need)
	}

	for _, h := range v.Hypo {
		if h.Difference <= 0 || h.Simulated.Mandatory.Base >= h.Original.Mandatory.Base {
			t.Errorf("%s: a hypothetical that removes nothing is listed: %+v", h.Unit.Name, h)
		}
		if h.Original.Mandatory != v.Projection.Mandatory {
			t.Errorf("%s: the comparison starts from a different plan", h.Unit.Name)
		}
	}

	if post := snapshot(t, s, goal, pid); !reflect.DeepEqual(pre, post) {
		t.Error("looking at the alternatives changed saved data")
	}
	if _, ok, _ := st.LatestPlan(ctx, goal); !ok {
		t.Error("the saved path disappeared")
	}
}

func TestRequirementHypotheticalIsRecomputedByThePlannerAndChangesNothingSaved(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid := profileFor(t, s)
	goal := confirmedGoal(t, s, pid, map[string]Judgement{
		"SQL": decide(learning.Must, 0, 2), "PostgreSQL": decide(learning.Must, 0, 2),
	})
	recalculate(t, s, goal)
	if err := s.SetDeadline(ctx, goal, "2026-12-09", today); err != nil {
		t.Fatal(err)
	}
	pre := snapshot(t, s, goal, pid)
	v, _ := s.Deadline(ctx, goal, today)
	if len(v.Hypo) == 0 {
		t.Fatalf("no requirement what-ifs; unchanged: %v", v.Unchanged)
	}
	for _, h := range v.Hypo {
		if h.Unit.Name == "" || h.Unit.Key == "" {
			t.Errorf("a hypothetical lacks the requirement it changes: %+v", h.Unit)
		}
		// Recompute the same change independently, with the real planner.
		reqs, choices, err := s.requirements(ctx, goal)
		if err != nil {
			t.Fatal(err)
		}
		in, _ := s.inputs(ctx, goal)
		relaxed := learning.Relax(reqs, h.Unit.Key)
		plan, _, err := learning.PlanFor(relaxed, learning.Fold(in.log), s.tax, choices)
		if err != nil {
			t.Fatal(err)
		}
		if orig, _ := s.Path(ctx, goal); plan.LearnMinutes() > snapshotMinutes(orig) {
			t.Errorf("%s: simulated plan is larger than the original", h.Unit.Name)
		}
	}
	if post := snapshot(t, s, goal, pid); !reflect.DeepEqual(pre, post) {
		t.Error("simulating requirement changes changed saved data")
	}
	// The saved requirements still say what they said.
	view, _ := s.Goal(ctx, goal)
	for _, r := range view.Requirements {
		if (r.Name == "SQL" || r.Name == "PostgreSQL") && r.Importance != learning.Must {
			t.Errorf("%s was changed to %v", r.Name, r.Importance)
		}
	}
}

func TestPassingAnAssessmentReducesTheDeadlineWork(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	_, goal := sqlGoal(t, s, true)
	if err := s.SetDeadline(ctx, goal, "2026-12-20", today); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Deadline(ctx, goal, today)
	if before.Projection.Mandatory.Base == 0 {
		t.Fatal("the check should count before the assessment")
	}
	submit(t, s, goal, "sql-practice-2-a", 3)
	after, _ := s.Deadline(ctx, goal, today)
	if !after.Shown {
		t.Fatalf("a recompiled path should be current: %q", after.Gate)
	}
	if after.Projection.Mandatory.Base >= before.Projection.Mandatory.Base {
		t.Errorf("mandatory %d -> %d: the passed check should leave the plan", before.Projection.Mandatory.Base, after.Projection.Mandatory.Base)
	}
	if after.Projection.Label != learning.LabelFits {
		t.Errorf("nothing mandatory is left but the label is %q", after.Projection.Label)
	}
}

func TestNoLabelPromisesReadiness(t *testing.T) {
	for _, l := range []learning.Feasibility{learning.LabelFits, learning.LabelMayFit, learning.LabelExceeds, learning.LabelCannot, learning.LabelNoDeadline} {
		low := strings.ToLower(string(l))
		for _, banned := range []string{"ready", "guarantee", "verified", "%"} {
			if strings.Contains(low, banned) {
				t.Errorf("label %q contains %q", l, banned)
			}
		}
	}
}

func TestEstimatePolicyIsValidatedAndUsed(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	if err := s.SetEstimatePolicy(learning.Policy{LowPercent: 120, HighPercent: 100}); err == nil {
		t.Error("an inverted policy was accepted")
	}
	_, goal := sqlGoal(t, s, false)
	if err := s.SetDeadline(ctx, goal, "2026-12-20", today); err != nil {
		t.Fatal(err)
	}
	def, _ := s.Deadline(ctx, goal, today)
	if err := s.SetEstimatePolicy(learning.Policy{LowPercent: 50, HighPercent: 300}); err != nil {
		t.Fatal(err)
	}
	wide, _ := s.Deadline(ctx, goal, today)
	if wide.Projection.Mandatory.High <= def.Projection.Mandatory.High || wide.Projection.Mandatory.Base != def.Projection.Mandatory.Base {
		t.Errorf("default %+v, wide %+v", def.Projection.Mandatory, wide.Projection.Mandatory)
	}
}
