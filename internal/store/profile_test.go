package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

func note(profile int64, kind learning.EvidenceKind, level learning.Level) learning.Evidence {
	return learning.Evidence{
		Profile: profile, Skill: "px:92", Name: "SQL", Aspect: learning.Practice,
		Kind: kind, Level: level, At: time.Now(), Ref: fmt.Sprintf("set-%d", time.Now().UnixNano()),
	}
}

func TestProfilePersists(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.db")
	s := open(t, path)
	id := newProfile(t, s, "Ada")
	p, err := s.Profile(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Name, p.Headline, p.Experience, p.Years, p.WeeklyMinutes, p.UpdatedAt = "Ada L.", "Backend", "Fictional services", 7, 480, time.Now()
	if err := s.UpdateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := open(t, path).Profile(ctx, id)
	if err != nil || got.Name != "Ada L." || got.Years != 7 || got.WeeklyMinutes != 480 || got.Experience != "Fictional services" {
		t.Fatalf("profile = %+v, err = %v", got, err)
	}
	if _, err := open(t, path).Profile(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestGoalBelongsToOneProfile(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	ada, grace := newProfile(t, s, "Ada"), newProfile(t, s, "Grace")
	goal := newGoalFor(t, s, ada)
	newGoalFor(t, s, grace)

	if goals, err := s.Goals(ctx, ada); err != nil || len(goals) != 1 || goals[0].ID != goal {
		t.Errorf("Ada's goals = %+v, %v", goals, err)
	}
	if goals, err := s.Goals(ctx, 0); err != nil || len(goals) != 2 {
		t.Errorf("all goals = %d, %v", len(goals), err)
	}
	if _, err := s.CreateGoal(ctx, learning.Goal{ProfileID: 999, Kind: learning.KindJob, Title: "t", Text: "x", Source: learning.SourceNone, CreatedAt: time.Now()}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a goal for an unknown profile: err = %v", err)
	}
	// The database itself refuses to move a goal to another profile.
	_, err := s.db.ExecContext(ctx, `UPDATE goals SET profile_id = ? WHERE id = ?`, grace, goal)
	if err == nil || !strings.Contains(err.Error(), "another profile") {
		t.Errorf("reassignment err = %v", err)
	}
	if g, _ := s.Goal(ctx, goal); g.ProfileID != ada {
		t.Errorf("goal moved to profile %d", g.ProfileID)
	}
}

func TestEvidenceIsAppendOnly(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	p := newProfile(t, s, "Ada")
	id, err := s.AppendEvidence(ctx, note(p, learning.Pass, 2))
	if err != nil {
		t.Fatal(err)
	}

	for name, stmt := range map[string]string{
		"update": `UPDATE evidence SET level = 3 WHERE id = ?`,
		"delete": `DELETE FROM evidence WHERE id = ?`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt, id); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s was not refused: %v", name, err)
		}
	}
	if log, _ := s.Evidence(ctx, p); len(log) != 1 || log[0].Level != 2 {
		t.Errorf("log = %+v", log)
	}
}

func TestEvidenceRejectsInvalidRecords(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	p := newProfile(t, s, "Ada")

	if _, err := s.AppendEvidence(ctx, note(p, learning.Pass, 0)); !errors.Is(err, learning.ErrInvalidEvidence) {
		t.Errorf("level 0 pass: %v", err)
	}
	if _, err := s.AppendEvidence(ctx, note(999, learning.Pass, 1)); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}

func TestRetractionKeepsTheRecordAndIsScopedToItsProfile(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	ada, grace := newProfile(t, s, "Ada"), newProfile(t, s, "Grace")
	pass, err := s.AppendEvidence(ctx, note(ada, learning.Pass, 3))
	if err != nil {
		t.Fatal(err)
	}

	// Another profile cannot retract Ada's evidence.
	if _, err := s.AppendEvidence(ctx, learning.Evidence{Profile: grace, Kind: learning.Retraction, Retracts: pass, At: time.Now()}); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-profile retraction: %v", err)
	}

	r, err := s.AppendEvidence(ctx, learning.Evidence{Profile: ada, Kind: learning.Retraction, Retracts: pass, Note: "entered by mistake", At: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendEvidence(ctx, learning.Evidence{Profile: ada, Kind: learning.Retraction, Retracts: pass, At: time.Now()}); !errors.Is(err, ErrBadRetraction) {
		t.Errorf("second retraction: %v", err)
	}
	if _, err := s.AppendEvidence(ctx, learning.Evidence{Profile: ada, Kind: learning.Retraction, Retracts: r, At: time.Now()}); !errors.Is(err, ErrBadRetraction) {
		t.Errorf("retracting a retraction: %v", err)
	}

	log, err := s.Evidence(ctx, ada)
	if err != nil || len(log) != 2 {
		t.Fatalf("log = %+v, %v: the retracted record must stay on file", log, err)
	}
	if log[1].Skill != "px:92" || log[1].Aspect != learning.Practice || log[1].Note != "entered by mistake" {
		t.Errorf("retraction = %+v", log[1])
	}
	comp, err := s.Competency(ctx, ada)
	if err != nil || comp.State("px:92", learning.Practice).Supported != 0 {
		t.Errorf("a retracted pass still counts: %+v, %v", comp, err)
	}
	if other, _ := s.Evidence(ctx, grace); len(other) != 0 {
		t.Errorf("evidence leaked to another profile: %+v", other)
	}
}

func TestConfirmationRules(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	id := newGoal(t, s)

	if err := s.ConfirmRequirements(ctx, id); !errors.Is(err, ErrNoneNeeded) {
		t.Errorf("empty goal: %v", err)
	}
	if err := s.SaveExtraction(ctx, id, learning.SourceFallback, "", []learning.Requirement{
		req("px:92", "SQL", learning.Unconfirmed), req("px:75", "Python", learning.NotRequired),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmRequirements(ctx, id); !errors.Is(err, ErrUndecided) {
		t.Errorf("unconfirmed left: %v", err)
	}
	if g, _ := s.Goal(ctx, id); g.Confirmed {
		t.Error("a refused confirmation must change nothing")
	}

	reqs, _ := s.Requirements(ctx, id)
	if err := s.UpdateRequirement(ctx, id, reqs[0].ID, 2, 2, learning.Must, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmRequirements(ctx, id); err != nil {
		t.Fatal(err)
	}
	g, _ := s.Goal(ctx, id)
	if !g.Confirmed || g.NeedsConfirmation() {
		t.Errorf("goal = %+v", g)
	}

	// A model retry cannot replace what the developer confirmed.
	if err := s.SaveExtraction(ctx, id, learning.SourceLive, "", []learning.Requirement{req("px:92", "SQL", learning.Nice), req("px:13", "Docker", learning.Must)}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, s, id); !slices.Equal(got, []string{"Docker:must", "Python:not_required", "SQL:must"}) {
		t.Errorf("after retry: %v", got)
	}
	// ...but it does change the requirements, so the confirmation is out of date.
	if g, _ := s.Goal(ctx, id); !g.Edited() {
		t.Errorf("a changed requirement set must need confirming again: %+v", g)
	}
}

func TestEveryRequirementChangeInvalidatesConfirmation(t *testing.T) {
	ctx := context.Background()
	changes := map[string]func(s *Store, goal int64, req Requirement) error{
		"update": func(s *Store, goal int64, r Requirement) error {
			return s.UpdateRequirement(ctx, goal, r.ID, 1, 1, learning.Nice, 0)
		},
		"remove": func(s *Store, goal int64, r Requirement) error { return s.RemoveRequirement(ctx, goal, r.ID) },
		"add": func(s *Store, goal int64, _ Requirement) error {
			return s.AddRequirement(ctx, goal, req("px:13", "Docker", learning.Nice))
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			s := open(t, filepath.Join(t.TempDir(), "app.db"))
			id := newGoal(t, s)
			if err := s.AddRequirement(ctx, id, req("px:92", "SQL", learning.Must)); err != nil {
				t.Fatal(err)
			}
			if err := s.ConfirmRequirements(ctx, id); err != nil {
				t.Fatal(err)
			}
			reqs, _ := s.Requirements(ctx, id)
			if err := change(s, id, reqs[0]); err != nil {
				t.Fatal(err)
			}
			if g, _ := s.Goal(ctx, id); !g.NeedsConfirmation() {
				t.Error("the confirmation should be out of date")
			}
		})
	}
}

func TestRouteChoices(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	id := newGoal(t, s)
	if err := s.SetAltChoice(ctx, id, 1, "px:56"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAltChoice(ctx, id, 1, "px:52"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.AltChoices(ctx, id); err != nil || got[1] != "px:52" || len(got) != 1 {
		t.Errorf("choices = %v, %v", got, err)
	}
	if err := s.SetAltChoice(ctx, 999, 1, "px:52"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown goal: %v", err)
	}
}

// TestMigrationKeepsMilestone1Data builds a database exactly as the first
// release left it, then opens it with the current code.
func TestMigrationKeepsMilestone1Data(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")

	old, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		migrations[0],
		`PRAGMA user_version = 1`,
		`INSERT INTO goals (id, kind, title, source_text, source, note, created_at)
			VALUES (7, 'job', 'Fictional role', 'You need SQL.', 'live', 'kept', '2026-12-01T10:00:00Z')`,
		`INSERT INTO requirements (goal_id, skill_id, skill_name, concept_level, practice_level, importance, origin, quote, touched)
			VALUES (7, 'px:92', 'SQL', 2, 2, 'must', 'explicit', 'You need SQL.', 1)`,
		`INSERT INTO llm_calls (operation, model, outcome, input_tokens, output_tokens, duration_ms, created_at)
			VALUES ('extract', 'm', 'ok', 10, 5, 100, '2026-12-01T10:00:00Z')`,
	} {
		if _, err := old.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s := open(t, path)
	g, err := s.Goal(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if g.Title != "Fictional role" || g.Text != "You need SQL." || g.Note != "kept" || g.Source != learning.SourceLive {
		t.Errorf("goal changed by the migration: %+v", g)
	}
	if g.ProfileID == 0 {
		t.Fatal("the saved goal was not attached to a profile")
	}
	if g.Confirmed {
		t.Error("nobody confirmed these requirements: the migration must not pretend they were")
	}
	p, err := s.Profile(ctx, g.ProfileID)
	if err != nil || p.Name != "Imported profile" {
		t.Errorf("profile = %+v, %v", p, err)
	}
	if got := names(t, s, 7); !slices.Equal(got, []string{"SQL:must"}) {
		t.Errorf("requirements = %v", got)
	}
	if calls, _ := s.Calls(ctx); len(calls) != 1 {
		t.Errorf("usage records = %d", len(calls))
	}

	// Opening it again changes nothing and creates no second profile.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	again := open(t, path)
	if profiles, _ := again.Profiles(ctx); len(profiles) != 1 {
		t.Errorf("profiles after reopening = %d", len(profiles))
	}
}

func TestMigrationOfAnEmptyDatabaseCreatesNoProfile(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "fresh.db"))
	if profiles, err := s.Profiles(context.Background()); err != nil || len(profiles) != 0 {
		t.Errorf("profiles = %v, %v", profiles, err)
	}
}
