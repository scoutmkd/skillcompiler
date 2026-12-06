package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func req(skill, name string, importance learning.Importance) learning.Requirement {
	return learning.Requirement{
		Skill: taxonomy.ID(skill), Name: name, Concept: 2, Practice: 2,
		Importance: importance, Origin: learning.Explicit,
	}
}

func newProfile(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	id, err := s.CreateProfile(context.Background(), learning.Profile{
		Name: name, Headline: "Fictional developer", Years: 4, WeeklyMinutes: 300, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func newGoal(t *testing.T, s *Store) int64 {
	t.Helper()
	return newGoalFor(t, s, newProfile(t, s, "Fictional profile"))
}

func newGoalFor(t *testing.T, s *Store, profile int64) int64 {
	t.Helper()
	id, err := s.CreateGoal(context.Background(), learning.Goal{
		ProfileID: profile, Kind: learning.KindJob, Title: "t", Text: "text", Source: learning.SourceNone, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func names(t *testing.T, s *Store, goal int64) []string {
	t.Helper()
	reqs, err := s.Requirements(context.Background(), goal)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range reqs {
		out = append(out, r.Name+":"+string(r.Importance))
	}
	slices.Sort(out)
	return out
}

func TestDataSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.db")

	first := open(t, path)
	id := newGoal(t, first)
	if err := first.SaveExtraction(ctx, id, learning.SourceFallback, "n", []learning.Requirement{req("px:92", "SQL", learning.Must)}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := open(t, path)
	g, err := second.Goal(ctx, id)
	if err != nil || g.Source != learning.SourceFallback || g.Note != "n" || g.Text != "text" {
		t.Fatalf("goal = %+v, err = %v", g, err)
	}
	if got := names(t, second, id); !slices.Equal(got, []string{"SQL:must"}) {
		t.Errorf("requirements = %v", got)
	}
}

func TestNewExtractionKeepsUserDecisions(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	id := newGoal(t, s)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SaveExtraction(ctx, id, learning.SourceFallback, "", []learning.Requirement{
		req("px:92", "SQL", learning.Unconfirmed),
		req("px:75", "Python", learning.Unconfirmed),
		req("px:13", "Docker", learning.Unconfirmed),
	}))
	reqs, err := s.Requirements(ctx, id)
	must(err)
	must(s.UpdateRequirement(ctx, id, reqs[0].ID, 3, 1, learning.Must, 0)) // SQL corrected
	must(s.RemoveRequirement(ctx, id, reqs[1].ID))                         // Python removed
	must(s.AddRequirement(ctx, id, req("px:233", "Git", learning.Nice)))

	must(s.SaveExtraction(ctx, id, learning.SourceLive, "", []learning.Requirement{
		req("px:92", "SQL", learning.Nice),
		req("px:75", "Python", learning.Must),
		req("px:88", "Kubernetes", learning.Must),
	}))

	want := []string{"Git:nice", "Kubernetes:must", "SQL:must"}
	if got := names(t, s, id); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	must(s.AddRequirement(ctx, id, req("px:75", "Python", learning.Nice)))
	if got := names(t, s, id); !slices.Contains(got, "Python:nice") {
		t.Errorf("adding a removed skill should restore it: %v", got)
	}
}

func TestMissingAndForeignRows(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	a, b := newGoal(t, s), newGoal(t, s)
	if err := s.AddRequirement(ctx, a, req("px:92", "SQL", learning.Must)); err != nil {
		t.Fatal(err)
	}
	reqs, err := s.Requirements(ctx, a)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Goal(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("Goal(999) err = %v", err)
	}
	// A requirement can only be changed through its own goal.
	if err := s.RemoveRequirement(ctx, b, reqs[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-goal remove err = %v", err)
	}
	if err := s.AddRequirement(ctx, 999, req("px:92", "SQL", learning.Must)); err == nil {
		t.Error("foreign key must reject an unknown goal")
	}
}

func TestFailedSaveChangesNothing(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "app.db"))
	id := newGoal(t, s)
	if err := s.SaveExtraction(ctx, id, learning.SourceLive, "good", []learning.Requirement{req("px:92", "SQL", learning.Must)}); err != nil {
		t.Fatal(err)
	}

	invalid := req("px:75", "Python", "bogus") // violates a CHECK constraint
	if err := s.SaveExtraction(ctx, id, learning.SourceFallback, "bad", []learning.Requirement{invalid}); err == nil {
		t.Fatal("expected the write to fail")
	}

	g, err := s.Goal(ctx, id)
	if err != nil || g.Source != learning.SourceLive || g.Note != "good" {
		t.Errorf("goal changed despite rollback: %+v %v", g, err)
	}
	if got := names(t, s, id); !slices.Equal(got, []string{"SQL:must"}) {
		t.Errorf("requirements changed despite rollback: %v", got)
	}
}
