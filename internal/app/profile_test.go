package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

func TestProfileValidation(t *testing.T) {
	s, _ := newService(t, nil)
	good := ProfileInput{Name: "Ada", Headline: "Backend", Years: 5, WeeklyHours: 6}
	tests := []struct {
		name   string
		change func(*ProfileInput)
		ok     bool
	}{
		{"valid", func(*ProfileInput) {}, true},
		{"blank name", func(in *ProfileInput) { in.Name = "  " }, false},
		{"long name", func(in *ProfileInput) { in.Name = strings.Repeat("x", 81) }, false},
		{"long headline", func(in *ProfileInput) { in.Headline = strings.Repeat("x", 121) }, false},
		{"long experience", func(in *ProfileInput) { in.Experience = strings.Repeat("x", 2001) }, false},
		{"negative years", func(in *ProfileInput) { in.Years = -1 }, false},
		{"absurd years", func(in *ProfileInput) { in.Years = 61 }, false},
		{"no time", func(in *ProfileInput) { in.WeeklyHours = 0 }, false},
		{"too much time", func(in *ProfileInput) { in.WeeklyHours = 81 }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := good
			tt.change(&in)
			_, err := s.CreateProfile(context.Background(), in)
			var inputErr *InputError
			if tt.ok != (err == nil) || (err != nil && !errors.As(err, &inputErr)) {
				t.Errorf("err = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}

func TestProfileCreateEditReview(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	id, err := s.CreateProfile(ctx, ProfileInput{Name: "Ada", Years: 2, WeeklyHours: 4})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateProfile(ctx, id, ProfileInput{Name: "Ada L.", Headline: "Data engineer", Experience: "Fictional pipelines", Years: 6, WeeklyHours: 10}); err != nil {
		t.Fatal(err)
	}
	v, err := s.Profile(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p := v.Profile
	if p.Name != "Ada L." || p.Headline != "Data engineer" || p.Years != 6 || p.WeeklyMinutes != 600 {
		t.Errorf("profile = %+v", p)
	}
	if err := s.UpdateProfile(ctx, 999, ProfileInput{Name: "x", WeeklyHours: 1}); err == nil {
		t.Error("updating a missing profile must fail")
	}
}

func skillRow(t *testing.T, v ProfileView, name string) SkillRow {
	t.Helper()
	for _, r := range v.Skills {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no skill %q in %+v", name, v.Skills)
	return SkillRow{}
}

func TestClaimsAreAppendedPerAspect(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)

	if err := s.SetClaim(ctx, pid, "postgres", 3, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetClaim(ctx, pid, "PostgreSQL", 3, 2); err != nil { // only practice changed
		t.Fatal(err)
	}
	if err := s.SetClaim(ctx, pid, "Apache Kafka", 1, 0); err != nil { // custom skill
		t.Fatal(err)
	}

	v, err := s.Profile(ctx, pid)
	if err != nil {
		t.Fatal(err)
	}
	pg := skillRow(t, v, "PostgreSQL")
	if pg.Aspects[0].Aspect != learning.Concept || pg.Aspects[0].Claimed != 3 || pg.Aspects[1].Claimed != 2 {
		t.Errorf("PostgreSQL = %+v", pg)
	}
	if k := skillRow(t, v, "Apache Kafka"); k.Skill != "x:apache-kafka" || k.Aspects[0].Claimed != 1 {
		t.Errorf("Kafka = %+v", k)
	}
	log, _ := st.Evidence(ctx, pid)
	if len(log) != 4 { // 2 + 1 + 1: the unchanged concept level was not written again
		t.Errorf("log has %d records, want 4", len(log))
	}

	var inputErr *InputError
	if err := s.SetClaim(ctx, pid, "SQL", 4, 0); !errors.As(err, &inputErr) {
		t.Errorf("invalid level err = %v", err)
	}
	if err := s.SetClaim(ctx, 999, "SQL", 1, 1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown profile err = %v", err)
	}
}

func TestChangingAClaimNeverRewritesAssessmentHistory(t *testing.T) {
	ctx := context.Background()
	s, st := newService(t, nil)
	pid := profileFor(t, s)

	if err := s.SetClaim(ctx, pid, "SQL", 3, 3); err != nil {
		t.Fatal(err)
	}
	// An assessment result, written the way a later milestone will write it.
	for _, e := range []learning.Evidence{
		{Profile: pid, Skill: "px:92", Name: "SQL", Aspect: learning.Practice, Kind: learning.Pass, Level: 2, Ref: "set-1", At: time.Now()},
		{Profile: pid, Skill: "px:92", Name: "SQL", Aspect: learning.Practice, Kind: learning.Fail, Level: 1, Ref: "set-2", At: time.Now()},
	} {
		if _, err := st.AppendEvidence(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetClaim(ctx, pid, "SQL", 1, 1); err != nil {
		t.Fatal(err)
	}

	v, _ := s.Profile(ctx, pid)
	practice := skillRow(t, v, "SQL").Aspects[1]
	if practice.Claimed != 1 || practice.Supported != 2 || len(practice.OpenFails) != 1 {
		t.Errorf("practice = %+v", practice)
	}
	if practice.Contradiction == "" {
		t.Error("the contradiction must stay visible")
	}
	if len(v.History) != 6 {
		t.Errorf("history has %d records, want all 6", len(v.History))
	}

	// Only skills that are in the profile can be withdrawn.
	var notThere *InputError
	if err := s.ClearClaim(ctx, pid, "x:never-heard-of-it"); !errors.As(err, &notThere) {
		t.Errorf("clearing an unknown skill: %v", err)
	}

	// Withdrawing the claim hides nothing that was assessed.
	if err := s.ClearClaim(ctx, pid, "px:92"); err != nil {
		t.Fatal(err)
	}
	v, _ = s.Profile(ctx, pid)
	if practice := skillRow(t, v, "SQL").Aspects[1]; practice.Claimed != 0 || practice.Supported != 2 {
		t.Errorf("practice after withdrawing = %+v", practice)
	}
}

func TestGapsRequireConfirmation(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	v := create(t, s, "We need SQL. Python experience is not required.") // fallback: everything unconfirmed

	gaps, err := s.Gaps(ctx, v.Goal.ID)
	if err != nil || gaps.Ready {
		t.Fatalf("an unconfirmed goal must not be analysed: %+v, %v", gaps, err)
	}
	for _, r := range v.Requirements {
		if r.Importance != learning.Unconfirmed {
			t.Errorf("%s was not left unconfirmed", r.Name)
		}
	}
	var inputErr *InputError
	if err := s.ConfirmRequirements(ctx, v.Goal.ID); !errors.As(err, &inputErr) {
		t.Fatalf("confirming with unconfirmed items: %v", err)
	}
	if v2, _ := s.Goal(ctx, v.Goal.ID); v2.Undecided != len(v.Requirements) || v2.Blocker == "" {
		t.Errorf("view = %+v", v2)
	}

	for _, r := range v.Requirements {
		imp := learning.Must
		if r.Name == "Python" {
			imp = learning.NotRequired
		}
		if err := s.UpdateRequirement(ctx, v.Goal.ID, r.ID, Judgement{Concept: 2, Practice: 2, Importance: imp, AltGroup: KeepGroup}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ConfirmRequirements(ctx, v.Goal.ID); err != nil {
		t.Fatal(err)
	}
	gaps, err = s.Gaps(ctx, v.Goal.ID)
	if err != nil || !gaps.Ready {
		t.Fatalf("gaps = %+v, %v", gaps, err)
	}
	sql, _ := gaps.Analysis.Gap("px:92")
	python, _ := gaps.Analysis.Gap("px:75")
	if sql.Status != learning.StatusMissing || python.Status != learning.StatusExcluded || python.Minutes != 0 {
		t.Errorf("SQL %s, Python %s", sql.Status, python.Status)
	}

	// An edit after confirming makes the confirmation out of date.
	if err := s.AddRequirement(ctx, v.Goal.ID, "Docker", Judgement{Concept: 1, Practice: 1, Importance: learning.Nice}); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.Goal(ctx, v.Goal.ID); !after.Goal.Edited() {
		t.Error("an edit after confirmation must be flagged")
	}
}

func TestGapsUseOnlyTheGoalsOwnProfile(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	ada, grace := profileFor(t, s), profileFor(t, s)
	if err := s.SetClaim(ctx, ada, "SQL", 3, 3); err != nil {
		t.Fatal(err)
	}

	goal := func(profile int64) int64 {
		id, err := s.CreateGoal(ctx, profile, learning.KindJob, "Fictional role", "We need SQL.")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateRequirement(ctx, id, firstRequirement(t, s, id), Judgement{Concept: 2, Practice: 2, Importance: learning.Must, AltGroup: 0}); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmRequirements(ctx, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	status := func(goalID int64) learning.Status {
		v, err := s.Gaps(ctx, goalID)
		if err != nil {
			t.Fatal(err)
		}
		g, _ := v.Analysis.Gap("px:92")
		return g.Status
	}
	if got := status(goal(ada)); got != learning.StatusSelfReported {
		t.Errorf("Ada's status = %s", got)
	}
	if got := status(goal(grace)); got != learning.StatusMissing {
		t.Errorf("Grace must not see Ada's claim: %s", got)
	}
}

func firstRequirement(t *testing.T, s *Service, goalID int64) int64 {
	t.Helper()
	v, err := s.Goal(context.Background(), goalID)
	if err != nil || len(v.Requirements) == 0 {
		t.Fatalf("requirements: %v, %v", v.Requirements, err)
	}
	return v.Requirements[0].ID
}

func TestChooseRouteOnlyAmongTheGroupMembers(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	id := create(t, s, "We use Java or Go.").Goal.ID
	for _, name := range []string{"Java", "Golang"} {
		if err := s.AddRequirement(ctx, id, name, Judgement{Concept: 2, Practice: 2, Importance: learning.Must, AltGroup: 1}); err != nil {
			t.Fatal(err)
		}
	}
	// The fallback may also have matched these two; they must not be unconfirmed.
	v, _ := s.Goal(ctx, id)
	for _, r := range v.Requirements {
		if r.Importance == learning.Unconfirmed {
			if err := s.UpdateRequirement(ctx, id, r.ID, Judgement{Importance: learning.NotRequired, AltGroup: KeepGroup}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ConfirmRequirements(ctx, id); err != nil {
		t.Fatal(err)
	}

	var inputErr *InputError
	if err := s.ChooseRoute(ctx, id, 1, "px:75"); !errors.As(err, &inputErr) {
		t.Errorf("a skill outside the group: %v", err)
	}
	if err := s.ChooseRoute(ctx, id, 2, "px:56"); !errors.As(err, &inputErr) {
		t.Errorf("a group that does not exist: %v", err)
	}
	if err := s.ChooseRoute(ctx, id, 1, taxonomy.ID("px:52")); err != nil {
		t.Fatal(err)
	}
	gaps, _ := s.Gaps(ctx, id)
	if len(gaps.Analysis.Groups) != 1 || gaps.Analysis.Groups[0].Chosen != "px:52" || gaps.Analysis.Groups[0].Route != learning.RouteChosen {
		t.Errorf("groups = %+v", gaps.Analysis.Groups)
	}
}
