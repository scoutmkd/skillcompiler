package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

func TestSimulateUsesTheServicesEngineAndLeavesRealDataAlone(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid, goal := sqlGoal(t, s, true)
	pre := snapshot(t, s, goal, pid)

	res, err := s.Simulate([]string{"req:px:13"})
	if err != nil || len(res.Cards) != 4 {
		t.Fatalf("%v, %d cards", err, len(res.Cards))
	}
	if post := snapshot(t, s, goal, pid); !reflect.DeepEqual(pre, post) {
		t.Error("the simulation changed saved data")
	}
	profiles, _ := s.Profiles(ctx)
	if len(profiles) != 1 {
		t.Errorf("the simulation created or removed profiles: %d", len(profiles))
	}

	// The estimate range and assessment bank are the real service's.
	if err := s.SetEstimatePolicy(learning.Policy{LowPercent: 50, HighPercent: 300}); err != nil {
		t.Fatal(err)
	}
	wide, _ := s.Simulate(nil)
	narrow, _ := newService(t, nil)
	base, _ := narrow.Simulate(nil)
	if wide.Cards[0].Before.Mandatory.High <= base.Cards[0].Before.Mandatory.High {
		t.Error("the simulation ignored the service's estimate policy")
	}
	if _, err := s.Simulate([]string{"req:px:nope"}); !errors.As(err, new(*InputError)) {
		t.Errorf("err = %v, want an input error", err)
	}
}

// TestDemonstrationInTheWorkspace follows the documented developer-side demo
// (docs/DEMO.md): the numbers asserted here are the ones the document gives, all
// produced by the engine. If the engine changes, this fails and the document must
// be updated with it.
func TestDemonstrationInTheWorkspace(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	pid, err := s.CreateProfile(ctx, ProfileInput{Name: "Jordan Example", Years: 7, WeeklyHours: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name              string
		concept, practice learning.Level
	}{{"Python", 3, 3}, {"SQL", 0, 2}, {"Docker", 0, 1}} {
		if err := s.SetClaim(ctx, pid, c.name, c.concept, c.practice); err != nil {
			t.Fatal(err)
		}
	}
	goal := confirmedGoalText(t, s, pid, "Fictional order-tracking service for an invented freight company. Written in Golang, with SQL, Docker and PostgreSQL.", map[string]Judgement{
		"Golang": decide(learning.Must, 2, 2), "SQL": decide(learning.Must, 0, 2),
		"Docker": decide(learning.Must, 1, 2), "PostgreSQL": decide(learning.Nice, 1, 1),
	})
	recalculate(t, s, goal)
	asOf := today.AddDate(0, 0, 8) // 14 December 2026
	if err := s.SetDeadline(ctx, goal, "2027-01-04", asOf); err != nil {
		t.Fatal(err)
	}
	view := func() DeadlineView {
		v, err := s.Deadline(ctx, goal, asOf)
		if err != nil || !v.Shown {
			t.Fatalf("%v %q", err, v.Gate)
		}
		return v
	}
	hypo := func(v DeadlineView, name string) learning.Hypothetical {
		for _, h := range v.Hypo {
			if h.Unit.Name == name {
				return h
			}
		}
		t.Fatalf("no what-if for %s", name)
		return learning.Hypothetical{}
	}

	v := view()
	p := v.Projection
	if p.Capacity.Minutes != 900 || p.Capacity.Days != 21 || p.Mandatory != (learning.Estimate{Low: 830, Base: 1100, High: 1640}) || p.Margin.Base != -200 {
		t.Fatalf("start: capacity %+v, mandatory %+v, margin %+v", p.Capacity, p.Mandatory, p.Margin)
	}
	if p.Label != learning.LabelExceeds {
		t.Errorf("start label = %q", p.Label)
	}
	if len(v.Unblock) != 2 || v.Unblock[0].WeeklyMinutes != 390 || v.Unblock[0].NewDeadline != "2027-01-09" || v.Unblock[1].WeeklyMinutes != 570 {
		t.Errorf("unblocking = %+v", v.Unblock)
	}
	if h := hypo(v, "Docker"); h.Simulated.Mandatory.Base != 680 || !h.FitsBase || h.FitsUpper {
		t.Errorf("Docker what-if = %+v", h.Simulated.Mandatory)
	}
	if h := hypo(v, "SQL"); h.Difference != 20 || h.FitsBase {
		t.Errorf("SQL what-if: removes %d, fits %v", h.Difference, h.FitsBase)
	}

	// A passed SQL check closes the claimed-but-unassessed SQL check.
	submit(t, s, goal, "sql-practice-2-a", 3)
	if v = view(); v.Projection.Mandatory.Base != 1080 || v.PathSeq != 2 {
		t.Errorf("after the SQL pass: mandatory %d, path %d", v.Projection.Mandatory.Base, v.PathSeq)
	}
	// A finished activity shortens the work but is not an assessment.
	if err := s.CompleteStep(ctx, goal, "learn:px:13:concept"); err != nil {
		t.Fatal(err)
	}
	if v = view(); v.Projection.Mandatory.Base != 1040 || v.Projection.Margin.Base != -140 || v.PathSeq != 3 {
		t.Errorf("after the activity: mandatory %d, margin %d, path %d", v.Projection.Mandatory.Base, v.Projection.Margin.Base, v.PathSeq)
	}
	// The figures shown in docs/RUNBOOK.md at this point: +1 h a week or +4 days
	// for the baseline, and Docker as desirable removing 6 h 20 min of mandatory work.
	if u := v.Unblock[0]; u.Target != "baseline" || u.ExtraWeekly != 60 || u.ExtraDays != 4 || u.WeeklyMinutes != 360 {
		t.Errorf("baseline unblocking = %+v", u)
	}
	if h := hypo(v, "Docker"); h.Difference != 380 || h.Simulated.Mandatory.Base != 660 || !h.FitsBase || h.FitsUpper {
		t.Errorf("Docker what-if: removes %d, simulated %d", h.Difference, h.Simulated.Mandatory.Base)
	}
	// A later start date, kept as a separate scenario, is what removes the pressure.
	if err := s.SetDeadline(ctx, goal, "2027-01-18", asOf); err != nil {
		t.Fatal(err)
	}
	if v = view(); v.Projection.Capacity.Minutes != 1500 || v.Projection.Margin.Base != 460 || v.Projection.Margin.High != -50 || v.Projection.Label != learning.LabelMayFit {
		t.Errorf("later start: %+v", v.Projection.Margin)
	}
}
