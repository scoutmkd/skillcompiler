package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

func onePlan(name string) learning.Plan {
	return learning.Plan{Steps: []learning.Step{{
		ID: "learn:px:92:practice", Kind: learning.StepLearn, Skill: "px:92", Name: name,
		Aspect: learning.Practice, Target: 2, Minutes: 480, Reason: learning.Reason{Code: "MISSING", Text: "why"},
	}}}
}

func TestPlansAreNumberedPerGoalAndSurviveReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.db")
	s := open(t, path)
	a, b := newGoal(t, s), newGoal(t, s)

	if _, ok, err := s.LatestPlan(ctx, a); ok || err != nil {
		t.Fatalf("a goal without a path: %v, %v", ok, err)
	}
	for i, want := range []int{1, 2} {
		seq, err := s.SavePlan(ctx, a, "first", onePlan("SQL"), []learning.Change{{Kind: learning.ChangeAdded, Code: "X", Text: "t"}}, time.Now())
		if err != nil || seq != want {
			t.Fatalf("save %d: seq %d, %v", i, seq, err)
		}
	}
	if seq, err := s.SavePlan(ctx, b, "first", onePlan("SQL"), nil, time.Now()); err != nil || seq != 1 {
		t.Errorf("another goal starts at 1: %d, %v", seq, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = open(t, path)
	latest, ok, err := s.LatestPlan(ctx, a)
	if err != nil || !ok || latest.Seq != 2 || latest.Plan.Steps[0].Name != "SQL" || len(latest.Changes) != 1 || latest.Hash != onePlan("SQL").Hash() {
		t.Fatalf("latest = %+v, %v, %v", latest, ok, err)
	}
	if all, _ := s.Plans(ctx, a); len(all) != 2 || all[0].Seq != 2 {
		t.Errorf("history = %d entries", len(all))
	}
}

func TestSnapshotsAreImmutable(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	id := newGoal(t, s)
	if _, err := s.SavePlan(ctx, id, "first", onePlan("SQL"), nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{`UPDATE plans SET body = '{}'`, `DELETE FROM plans`} {
		if _, err := s.db.ExecContext(ctx, stmt); err == nil || !strings.Contains(err.Error(), "immutable") {
			t.Errorf("%s: %v", stmt, err)
		}
	}
}

func TestFailedSaveLeavesNoEvidenceBehind(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	profile := newProfile(t, s, "Ada")
	done := learning.Evidence{Profile: profile, Skill: "px:92", Name: "SQL", Aspect: learning.Practice, Kind: learning.Completion, Level: 2, At: time.Now()}

	// The goal does not exist, so the snapshot cannot be saved.
	if _, err := s.SavePlan(ctx, 999, "step", onePlan("SQL"), nil, time.Now(), done); err == nil {
		t.Fatal("expected the save to fail")
	}
	if log, _ := s.Evidence(ctx, profile); len(log) != 0 {
		t.Errorf("evidence written although the path was not saved: %+v", log)
	}

	// Invalid evidence stops the path from being saved.
	goal := newGoalFor(t, s, profile)
	bad := done
	bad.Level = 0
	if _, err := s.SavePlan(ctx, goal, "step", onePlan("SQL"), nil, time.Now(), bad); !errors.Is(err, learning.ErrInvalidEvidence) {
		t.Errorf("err = %v", err)
	}
	if _, ok, _ := s.LatestPlan(ctx, goal); ok {
		t.Error("a path was saved although its evidence was invalid")
	}

	// Together they succeed.
	if _, err := s.SavePlan(ctx, goal, "step", onePlan("SQL"), nil, time.Now(), done); err != nil {
		t.Fatal(err)
	}
	if log, _ := s.Evidence(ctx, profile); len(log) != 1 {
		t.Errorf("log = %+v", log)
	}
}
