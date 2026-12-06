package simulate

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

var loadTaxonomy = sync.OnceValues(func() (*taxonomy.Taxonomy, error) { return taxonomy.Load(skillcompiler.SkillsJSON) })

func engine(t *testing.T) Engine {
	t.Helper()
	tax, err := loadTaxonomy()
	if err != nil {
		t.Fatal(err)
	}
	return Engine{Tax: tax, Policy: learning.DefaultPolicy}
}

func run(t *testing.T, relax ...string) Result {
	t.Helper()
	fx, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(engine(t), fx, relax)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func card(t *testing.T, r Result, name string) Card {
	t.Helper()
	for _, c := range r.Cards {
		if strings.HasPrefix(c.Profile.Name, name) {
			return c
		}
	}
	t.Fatalf("no profile %s", name)
	return Card{}
}

func TestResultsAreDeterministicAndStableInOrder(t *testing.T) {
	a, b := run(t), run(t)
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs differ")
	}
	var names []string
	for _, c := range a.Cards {
		names = append(names, c.Profile.Name)
	}
	if !slices.IsSorted(names) || len(names) != 4 {
		t.Errorf("profiles = %v", names)
	}
}

// The simulator has no scoring of its own: each figure must equal what the real
// planner and projection give for the same inputs, computed here independently.
func TestFiguresComeFromTheRealEngine(t *testing.T) {
	eng := engine(t)
	fx, _ := Load()
	reqs, err := fx.Brief.requirements(eng.Tax)
	if err != nil {
		t.Fatal(err)
	}
	asOf, _ := learning.ParseDeadline(fx.AsOf)
	res := run(t)
	for _, p := range fx.Profiles {
		facts, err := p.evidence(eng.Tax)
		if err != nil {
			t.Fatal(err)
		}
		plan, _, err := learning.PlanFor(reqs, learning.Fold(facts), eng.Tax, nil)
		if err != nil {
			t.Fatal(err)
		}
		capacity, _ := learning.CapacityFor(asOf, fx.Brief.Start, p.WeeklyHours*60)
		want := learning.Project(learning.Inputs{Plan: plan, Capacity: capacity, Policy: eng.Policy})
		got := card(t, res, p.Name).Before
		if got.Mandatory != want.Mandatory || got.Desirable != want.Desirable || got.Label != want.Label || got.Margin != want.Margin {
			t.Errorf("%s: simulator %+v, engine %+v", p.Name, got.Mandatory, want.Mandatory)
		}
	}
}

// The demonstration's documented results (docs/STATUS.md). They are asserted so
// that a change to the engine or the fixtures cannot leave the documentation
// describing something else.
func TestDemonstrationResults(t *testing.T) {
	res := run(t)
	for _, tc := range []struct {
		who              string
		capacity, mand   int
		label            learning.Feasibility
		baseMargin       int
		desirable        int
		hasTransferNote  bool
		wantStepsAtLeast int
		wantStepsAtMost  int
	}{
		{"Avery", 1800, 1040, learning.LabelFits, 760, 230, true, 6, 9},
		{"Blake", 2400, 1080, learning.LabelFits, 1320, 180, false, 4, 8},
		{"Casey", 1200, 985, learning.LabelMayFit, 215, 110, false, 3, 7},
		{"Devon", 1500, 1585, learning.LabelExceeds, -85, 230, false, 6, 9},
	} {
		c := card(t, res, tc.who)
		p := c.Before
		if p.Capacity.Minutes != tc.capacity || p.Mandatory.Base != tc.mand || p.Label != tc.label || p.Margin.Base != tc.baseMargin || p.Desirable.Base != tc.desirable {
			t.Errorf("%s: capacity %d, mandatory %+v, label %q, margin %d, desirable %d", tc.who, p.Capacity.Minutes, p.Mandatory, p.Label, p.Margin.Base, p.Desirable.Base)
		}
		note := false
		for _, cv := range c.Coverage {
			note = note || cv.Transfer != ""
		}
		if note != tc.hasTransferNote {
			t.Errorf("%s: transfer note = %v, want %v", tc.who, note, tc.hasTransferNote)
		}
		if c.Steps < tc.wantStepsAtLeast || c.Steps > tc.wantStepsAtMost {
			t.Errorf("%s: %d steps", tc.who, c.Steps)
		}
	}
}

func TestDifferencesAreExplainable(t *testing.T) {
	res := run(t)
	byReq := func(c Card, name string) Coverage {
		for _, cv := range c.Coverage {
			if cv.Name == name {
				return cv
			}
		}
		t.Fatalf("no %s", name)
		return Coverage{}
	}
	avery, blake, casey, devon := card(t, res, "Avery"), card(t, res, "Blake"), card(t, res, "Casey"), card(t, res, "Devon")
	// Passing the SQL check closes it; a claim leaves a check to do.
	if byReq(blake, "SQL").Minutes != 0 || byReq(avery, "SQL").Minutes == 0 || !strings.Contains(byReq(avery, "SQL").Standing, "claimed, not assessed") {
		t.Errorf("SQL: blake %+v, avery %+v", byReq(blake, "SQL"), byReq(avery, "SQL"))
	}
	// A passed Docker check removes the Docker work; a finished activity only shortens it.
	if byReq(casey, "Docker").Minutes != 0 || byReq(blake, "Docker").Minutes >= byReq(devon, "Docker").Minutes {
		t.Errorf("Docker: casey %d, blake %d, devon %d", byReq(casey, "Docker").Minutes, byReq(blake, "Docker").Minutes, byReq(devon, "Docker").Minutes)
	}
	// Java knowledge shortens Go; Python knowledge does not, and the page says nothing about it.
	if byReq(avery, "Golang").Minutes >= byReq(devon, "Golang").Minutes || byReq(blake, "Golang").Transfer != "" {
		t.Errorf("Golang: avery %d, devon %d", byReq(avery, "Golang").Minutes, byReq(devon, "Golang").Minutes)
	}
	if !strings.Contains(byReq(avery, "Golang").Transfer, "not proof") {
		t.Error("the transfer is not described as a starting point only")
	}
}

func TestHypotheticalChangeIsRecomputedAndNeverIncreasesWork(t *testing.T) {
	original := run(t)
	changed := run(t, "req:px:13") // Docker, mandatory in the brief
	for _, c := range changed.Cards {
		before := card(t, original, c.Profile.Name).Before
		if c.After == nil {
			t.Fatalf("%s: no simulated result", c.Profile.Name)
		}
		if !reflect.DeepEqual(c.Before, before) {
			t.Errorf("%s: the original result changed when something was simulated", c.Profile.Name)
		}
		if c.After.Mandatory.Base > c.Before.Mandatory.Base {
			t.Errorf("%s: making a requirement desirable added mandatory work", c.Profile.Name)
		}
		if c.After.Total != c.Before.Total {
			t.Errorf("%s: the simulation must move work between mandatory and desirable, not remove it (%+v -> %+v)", c.Profile.Name, c.Before.Total, c.After.Total)
		}
	}
	casey, devon := card(t, changed, "Casey"), card(t, changed, "Devon")
	if casey.After.Mandatory != casey.Before.Mandatory {
		t.Error("Casey has passed Docker, so nothing should change for them")
	}
	if devon.After.Mandatory.Base >= devon.Before.Mandatory.Base || devon.Before.Margin.Base >= 0 || devon.After.Margin.Base <= 0 {
		t.Errorf("Devon: %+v -> %+v", devon.Before.Margin, devon.After.Margin)
	}
	// The brief is shown as written, with the change marked.
	for _, r := range changed.Requirements {
		if r.Importance != learning.Must && r.Name != "PostgreSQL" {
			t.Errorf("%s: importance in the brief changed to %q", r.Name, r.Importance)
		}
		if r.Relaxed != (r.Name == "Docker") {
			t.Errorf("%s: relaxed = %v", r.Name, r.Relaxed)
		}
	}
}

func TestChangesMustNameAChangeableRequirement(t *testing.T) {
	fx, _ := Load()
	for _, key := range []string{"req:px:14", "req:px:nope", "", "group:3"} { // desirable, unknown, empty, no such group
		if _, err := Run(engine(t), fx, []string{key}); !errors.Is(err, ErrUnknownChange) {
			t.Errorf("%q: err = %v", key, err)
		}
	}
	// Order and repeats do not matter.
	a := run(t, "req:px:13", "req:px:52")
	b := run(t, "req:px:52", "req:px:13", "req:px:13")
	if !reflect.DeepEqual(a, b) {
		t.Error("the same changes in another order give another result")
	}
}

func TestEveryFixtureIsSyntheticAndPrivateHistoryCannotAppear(t *testing.T) {
	fx, _ := Load()
	eng := engine(t)
	for _, p := range fx.Profiles {
		if !strings.HasSuffix(p.Name, " Example") {
			t.Errorf("%s: not an obviously invented name", p.Name)
		}
		facts, err := p.evidence(eng.Tax)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range facts {
			if e.Note != "Synthetic fixture" || (e.Kind == learning.Pass && !strings.HasPrefix(e.Ref, SyntheticMark+":")) {
				t.Errorf("%s: a record is not marked synthetic: %+v", p.ID, e)
			}
			if e.Kind == learning.Fail || e.Kind == learning.Mixed || e.Kind == learning.Retraction {
				t.Errorf("%s: private-history kind %s", p.ID, e.Kind)
			}
		}
	}
	// A fixture with a failure is refused outright.
	bad := Profile{ID: "x", Name: "X Example", WeeklyHours: 4, Evidence: []Fact{{Skill: "SQL", Aspect: "practice", Kind: "fail", Level: 2}}}
	if _, err := bad.evidence(eng.Tax); !errors.Is(err, ErrFixture) {
		t.Errorf("a failed check was accepted: %v", err)
	}
}

func TestBriefValidationReusesTheDomainRules(t *testing.T) {
	eng := engine(t)
	ok := BriefReq{Skill: "SQL", Practice: 2, Importance: "must"}
	for name, b := range map[string]Brief{
		"empty":          {Title: "t"},
		"no title":       {Requirements: []BriefReq{ok}},
		"unknown skill":  {Title: "t", Requirements: []BriefReq{{Skill: "Klingon", Practice: 1, Importance: "must"}}},
		"duplicate":      {Title: "t", Requirements: []BriefReq{ok, ok}},
		"level too high": {Title: "t", Requirements: []BriefReq{{Skill: "SQL", Practice: 4, Importance: "must"}}},
		"no level":       {Title: "t", Requirements: []BriefReq{{Skill: "SQL", Importance: "must"}}},
		"unconfirmed":    {Title: "t", Requirements: []BriefReq{{Skill: "SQL", Practice: 1, Importance: "unconfirmed"}}},
		"bad group":      {Title: "t", Requirements: []BriefReq{{Skill: "SQL", Practice: 1, Importance: "must", AltGroup: 99}}},
	} {
		if _, err := b.requirements(eng.Tax); !errors.Is(err, ErrFixture) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := (Brief{Title: "t", Requirements: []BriefReq{ok}}).requirements(eng.Tax); err != nil {
		t.Error(err)
	}
}

func TestNothingRanksOrScoresAnyone(t *testing.T) {
	text := strings.ToLower(strings.Join(Limits, " "))
	for _, must := range []string{"not a suitability score", "hypothetical", "fictional"} {
		if !strings.Contains(text, must) {
			t.Errorf("limits lack %q", must)
		}
	}
}

// The sensitivity figures in docs/DEMO.md.
func TestDemonstrationSensitivity(t *testing.T) {
	for _, tc := range []struct {
		key, who string
		base     int
		margin   int
		label    learning.Feasibility
	}{
		{"req:px:13", "Devon", 1045, 455, learning.LabelMayFit},
		{"req:px:13", "Casey", 985, 215, learning.LabelMayFit},
		{"req:px:92", "Devon", 1200, 300, learning.LabelMayFit},
		{"req:px:92", "Casey", 600, 600, learning.LabelFits},
		{"req:px:52", "Devon", 925, 575, learning.LabelFits},
		{"req:px:52", "Casey", 385, 815, learning.LabelFits},
	} {
		c := card(t, run(t, tc.key), tc.who)
		if c.After == nil || c.After.Mandatory.Base != tc.base || c.After.Margin.Base != tc.margin || c.After.Label != tc.label {
			t.Errorf("%s with %s desirable: %+v", tc.who, tc.key, c.After)
		}
	}
}

// Review R10: members of a group of alternatives are changed together.
func TestAlternativeGroupMembersAreChangedAsOneUnit(t *testing.T) {
	fx, _ := Load()
	fx.Brief.Requirements = append(fx.Brief.Requirements,
		BriefReq{Skill: "Python", Practice: 1, Importance: "must", AltGroup: 1},
		BriefReq{Skill: "Java", Practice: 1, Importance: "must", AltGroup: 1})
	res, err := Run(engine(t), fx, []string{"group:1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res.Requirements {
		if r.Name == "Python" || r.Name == "Java" {
			if !r.Changeable || r.Key != "group:1" || !r.Relaxed {
				t.Errorf("%s: %+v", r.Name, r)
			}
		}
	}
}
