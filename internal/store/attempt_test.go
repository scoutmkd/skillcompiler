package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

func attemptFor(profile, goal int64, nonce, probe string) (learning.Attempt, *learning.Evidence) {
	now := time.Now()
	a := learning.Attempt{
		Profile: profile, Goal: goal, Skill: "px:92", Name: "SQL", Aspect: learning.Practice, Level: 2,
		ProbeSet: probe, Version: 1, Format: learning.FormatKeyed, Nonce: nonce,
		Answers: []learning.Answer{{Question: "q1", Option: "a"}}, Correct: 3, Total: 3,
		Outcome: learning.OutcomePass, Method: learning.KeyedMethod, Counted: true, At: now,
	}
	e := learning.Evidence{Profile: profile, Skill: "px:92", Name: "SQL", Aspect: learning.Practice, Kind: learning.Pass, Level: 2, Ref: probe, Goal: goal, At: now}
	return a, &e
}

func TestAttemptIsStoredWithItsEvidenceAndPaths(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	p := newProfile(t, s, "Ada")
	goal := newGoalFor(t, s, p)
	if _, err := s.SavePlan(ctx, goal, "first path", learning.Plan{}, nil, time.Now()); err != nil {
		t.Fatal(err)
	}

	a, e := attemptFor(p, goal, "n1", "sql-practice-2-a")
	a.SeqBefore = 1
	saved, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e, Plans: []PlanSave{{Trigger: "assessment", Plan: learning.Plan{Steps: []learning.Step{{ID: "x"}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == 0 || saved.Evidence == 0 || saved.SeqAfter != 2 {
		t.Fatalf("saved = %+v", saved)
	}
	got, err := s.Attempt(ctx, saved.ID)
	if err != nil || got.ProbeSet != "sql-practice-2-a" || len(got.Answers) != 1 || got.Evidence != saved.Evidence || !got.Counted {
		t.Fatalf("read back = %+v, %v", got, err)
	}
	if log, _ := s.Evidence(ctx, p); len(log) != 1 || log[0].ID != saved.Evidence || log[0].Ref != "sql-practice-2-a" {
		t.Errorf("evidence = %+v", log)
	}
	if by, found, _ := s.AttemptByNonce(ctx, p, "n1"); !found || by.ID != saved.ID {
		t.Errorf("by nonce: %+v %v", by, found)
	}
}

func TestAttemptsAreImmutable(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	p := newProfile(t, s, "Ada")
	goal := newGoalFor(t, s, p)
	a, e := attemptFor(p, goal, "n1", "set-1")
	saved, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e})
	if err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"reassign to another profile": `UPDATE attempts SET profile_id = 99 WHERE id = ?`,
		"change the skill":            `UPDATE attempts SET skill_id = 'px:75' WHERE id = ?`,
		"change the outcome":          `UPDATE attempts SET outcome = 'fail' WHERE id = ?`,
		"delete":                      `DELETE FROM attempts WHERE id = ?`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt, saved.ID); err == nil || !strings.Contains(err.Error(), "immutable") {
			t.Errorf("%s was not refused: %v", name, err)
		}
	}
}

func TestAttemptMustMatchItsEvidenceAndProfile(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	ada, grace := newProfile(t, s, "Ada"), newProfile(t, s, "Grace")
	goal := newGoalFor(t, s, ada)

	count := func(table string) (n int) {
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// An attempt for another profile's goal.
	a, e := attemptFor(grace, goal, "n1", "set-1")
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); err == nil {
		t.Error("an attempt for another profile's goal was stored")
	}
	// An attempt that names a different level than its evidence.
	a, e = attemptFor(ada, goal, "n2", "set-1")
	a.Level = 3
	_, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e, Plans: []PlanSave{{Trigger: "assessment"}}})
	if err == nil || !strings.Contains(err.Error(), "match the evidence") {
		t.Errorf("mismatched level: %v", err)
	}
	// A failure part-way leaves nothing: neither evidence nor the path snapshot.
	if count("attempts") != 0 || count("evidence") != 0 || count("plans") != 0 {
		t.Errorf("partial write: %d attempts, %d evidence, %d plans", count("attempts"), count("evidence"), count("plans"))
	}
	// A kind that does not match the outcome.
	a, e = attemptFor(ada, goal, "n3", "set-1")
	a.Outcome = learning.OutcomeFail
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); err == nil {
		t.Error("an outcome that disagrees with its evidence was stored")
	}
	// Evidence without a probe set is refused before anything is written.
	a, e = attemptFor(ada, goal, "n4", "set-1")
	e.Ref = ""
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); !errors.Is(err, learning.ErrInvalidEvidence) {
		t.Errorf("evidence without a reference: %v", err)
	}
}

func TestDuplicateNonceWritesNothing(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	p := newProfile(t, s, "Ada")
	goal := newGoalFor(t, s, p)
	a, e := attemptFor(p, goal, "same", "set-1")
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); err != nil {
		t.Fatal(err)
	}
	a, e = attemptFor(p, goal, "same", "set-1")
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); !errors.Is(err, ErrDuplicateAttempt) {
		t.Fatalf("duplicate: %v", err)
	}
	if log, _ := s.Evidence(ctx, p); len(log) != 1 {
		t.Errorf("a duplicate added evidence: %+v", log)
	}
	// The same nonce in another profile is a different submission.
	other := newProfile(t, s, "Grace")
	og := newGoalFor(t, s, other)
	a, e = attemptFor(other, og, "same", "set-1")
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); err != nil {
		t.Errorf("another profile: %v", err)
	}
}

func TestUnscoredAttemptHasNoEvidence(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	p := newProfile(t, s, "Ada")
	goal := newGoalFor(t, s, p)
	a, _ := attemptFor(p, goal, "n1", "set-1")
	a.Outcome, a.Format, a.Failure = learning.OutcomeUnscored, learning.FormatRubric, "provider unavailable"
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a}); err != nil {
		t.Fatal(err)
	}
	// An unscored attempt that claims evidence, or a scored one without, is refused.
	a2, e := attemptFor(p, goal, "n2", "set-1")
	a2.Outcome = learning.OutcomeUnscored
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a2, Evidence: e}); err == nil {
		t.Error("an unscored attempt with evidence was stored")
	}
	a3, _ := attemptFor(p, goal, "n3", "set-1")
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a3}); err == nil {
		t.Error("a scored attempt without evidence was stored")
	}
}

func TestMigrationFromSchema3KeepsEverything(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		migrations[0], migrations[1], migrations[2], `PRAGMA user_version = 3`,
		`INSERT INTO profiles (id, name, created_at, updated_at) VALUES (1, 'Ada', '2026-12-01T10:00:00Z', '2026-12-01T10:00:00Z')`,
		`INSERT INTO goals (id, kind, title, source_text, source, note, created_at, profile_id) VALUES (3, 'job', 'Role', 'SQL', 'none', '', '2026-12-01T10:00:00Z', 1)`,
		`INSERT INTO evidence (profile_id, skill_id, skill_name, aspect, kind, level, ref, created_at) VALUES (1, 'px:92', 'SQL', 'practice', 'self_report', 2, '', '2026-12-01T10:00:00Z')`,
		`INSERT INTO plans (goal_id, seq, trigger, plan_hash, body, created_at) VALUES (3, 1, 'first path', 'h', '{"plan":{"steps":[]},"changes":[]}', '2026-12-01T10:00:00Z')`,
	} {
		if _, err := old.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%.60s: %v", stmt, err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s := open(t, path)
	if log, _ := s.Evidence(ctx, 1); len(log) != 1 || log[0].Kind != learning.SelfReport {
		t.Errorf("evidence = %+v", log)
	}
	if snap, ok, _ := s.LatestPlan(ctx, 3); !ok || snap.Seq != 1 {
		t.Errorf("plan = %+v, %v", snap, ok)
	}
	if attempts, err := s.Attempts(ctx, 1); err != nil || len(attempts) != 0 {
		t.Errorf("attempts = %v, %v", attempts, err)
	}
	a, e := attemptFor(1, 3, "n1", "set-1")
	if _, err := s.SaveAssessment(ctx, AssessmentSave{Attempt: a, Evidence: e}); err != nil {
		t.Errorf("the migrated database cannot store an attempt: %v", err)
	}
}

func TestMigrationFromSchema4KeepsEverythingAndAddsDeadlines(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old4.db")
	old, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		migrations[0], migrations[1], migrations[2], migrations[3], `PRAGMA user_version = 4`,
		`INSERT INTO profiles (id, name, created_at, updated_at) VALUES (1, 'Ada', '2026-12-01T10:00:00Z', '2026-12-01T10:00:00Z')`,
		`INSERT INTO goals (id, kind, title, source_text, source, note, created_at, profile_id) VALUES (3, 'job', 'Role', 'SQL', 'none', '', '2026-12-01T10:00:00Z', 1)`,
		`INSERT INTO evidence (profile_id, skill_id, skill_name, aspect, kind, level, ref, created_at) VALUES (1, 'px:92', 'SQL', 'practice', 'self_report', 2, '', '2026-12-01T10:00:00Z')`,
		`INSERT INTO plans (goal_id, seq, trigger, plan_hash, body, created_at) VALUES (3, 1, 'first path', 'h', '{"plan":{"steps":[]},"changes":[]}', '2026-12-01T10:00:00Z')`,
	} {
		if _, err := old.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%.60s: %v", stmt, err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s := open(t, path)
	g, err := s.Goal(ctx, 3)
	if err != nil || g.Title != "Role" || g.Deadline != "" {
		t.Fatalf("goal = %+v, %v", g, err)
	}
	if log, _ := s.Evidence(ctx, 1); len(log) != 1 {
		t.Errorf("evidence = %+v", log)
	}
	if snap, ok, _ := s.LatestPlan(ctx, 3); !ok || snap.Seq != 1 {
		t.Errorf("plan = %+v", snap)
	}

	if err := s.SetDeadline(ctx, 3, "2027-01-15"); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Goal(ctx, 3); g.Deadline != "2027-01-15" || g.Title != "Role" {
		t.Errorf("goal = %+v", g)
	}
	if err := s.SetDeadline(ctx, 3, ""); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Goal(ctx, 3); g.Deadline != "" {
		t.Errorf("deadline not cleared: %+v", g)
	}
	if err := s.SetDeadline(ctx, 3, "soon"); err == nil {
		t.Error("the database accepted a deadline that is not a date")
	}
	if err := s.SetDeadline(ctx, 99, "2027-01-15"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown goal: %v", err)
	}
	// A deadline is not part of the path: no snapshot was written.
	if plans, _ := s.Plans(ctx, 3); len(plans) != 1 {
		t.Errorf("plans = %d", len(plans))
	}
}
