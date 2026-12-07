package learning

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// These tests cover audit finding G-01: a prerequisite shared by mandatory and
// desirable work is mandatory only up to the level the mandatory work needs,
// and from the level it starts at (G-01a); and its check, the level the
// mandatory work needs (G-01b).

func pythonPractice(t *testing.T, p Plan) Step {
	t.Helper()
	s, ok := p.Step("learn:px:75:practice")
	if !ok {
		t.Fatalf("no Python practice step in %v", ids(p))
	}
	return s
}

// project lays a plan over no deadline with the default range.
func project(p Plan) Projection {
	return Project(Inputs{Plan: p, Capacity: Capacity{State: NoDeadline}, Policy: DefaultPolicy})
}

// checkNoDoubleCount checks that mandatory and desirable work add up to the
// whole path, at every estimate, counting each step once.
func checkNoDoubleCount(t *testing.T, p Plan, pr Projection) {
	t.Helper()
	var whole Estimate
	for _, s := range p.Steps {
		whole = whole.add(DefaultPolicy.estimate(s))
	}
	if pr.Total != whole || pr.Mandatory.add(pr.Desirable) != whole {
		t.Errorf("total %+v, mandatory %+v + desirable %+v, steps %+v", pr.Total, pr.Mandatory, pr.Desirable, whole)
	}
}

func TestMandatoryLowerTargetWithDesirableHigherTarget(t *testing.T) {
	g := fakePlanGraph()
	plan := compile(t, []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0), // needs Python 2
		want(python, "Python", Nice, 0, 3, 0),
	}, Competency{}, g, nil)

	py := pythonPractice(t, plan)
	toTwo := EffortMinutes(Practice, 0, 2, 100)
	if !py.Must || py.Target != 3 || py.MustTarget != 2 || py.MustMinutes != toTwo || py.Minutes != EffortMinutes(Practice, 0, 3, 100) {
		t.Fatalf("Python step = %+v", py)
	}
	api, _ := plan.Step("learn:px:430:practice")
	pr := project(plan)
	if pr.MandatoryLearn.Base != api.Minutes+toTwo || pr.DesirableLearn.Base != py.Minutes-toTwo {
		t.Errorf("mandatory %+v, desirable %+v", pr.MandatoryLearn, pr.DesirableLearn)
	}
	// The lower and upper estimates of the mandatory part are those of a step of
	// its size; the desirable part takes the rest of the whole step's estimate.
	part := DefaultPolicy.estimate(Step{Kind: StepLearn, Minutes: toTwo})
	if want := DefaultPolicy.estimate(api).add(part); pr.MandatoryLearn != want {
		t.Errorf("mandatory = %+v, want %+v", pr.MandatoryLearn, want)
	}
	if want := DefaultPolicy.estimate(py).sub(part); pr.DesirableLearn != want {
		t.Errorf("desirable = %+v, want %+v", pr.DesirableLearn, want)
	}
	checkNoDoubleCount(t, plan, pr)

	// The schedule shows the two parts: levels 0 to 2 with the mandatory steps
	// and before FastAPI, levels 2 to 3 with the desirable ones.
	var parts []ScheduleItem
	for _, it := range pr.Schedule {
		if it.Step.ID == py.ID {
			parts = append(parts, it)
		}
	}
	if len(parts) != 2 || !parts[0].Partial || !parts[0].Step.Must || parts[0].Step.Target != 2 || parts[0].Minutes != toTwo ||
		parts[1].Step.Must || parts[1].Step.From != 2 || parts[1].Step.Target != 3 || parts[1].Minutes != py.Minutes-toTwo {
		t.Fatalf("schedule parts = %+v", parts)
	}
	if pr.Schedule[0].Step.ID != py.ID || pr.Schedule[1].Step.ID != api.ID {
		t.Errorf("order: %v then %v", pr.Schedule[0].Step.ID, pr.Schedule[1].Step.ID)
	}
}

func TestMandatoryHigherTargetWithDesirableLowerTarget(t *testing.T) {
	g := fakePlanGraph()
	plan := compile(t, []Requirement{
		want(python, "Python", Must, 0, 3, 0),
		want(pandas, "Pandas", Nice, 0, 1, 0), // needs Python 1
	}, Competency{}, g, nil)

	py := pythonPractice(t, plan)
	if !py.Must || py.Target != 3 || py.MustTarget != 0 || py.MustMinutes != 0 {
		t.Fatalf("a wholly mandatory step must not be split: %+v", py)
	}
	pd, _ := plan.Step("learn:px:173:practice")
	pr := project(plan)
	if pr.MandatoryLearn.Base != py.Minutes || pr.DesirableLearn.Base != pd.Minutes {
		t.Errorf("mandatory %+v, desirable %+v", pr.MandatoryLearn, pr.DesirableLearn)
	}
	checkNoDoubleCount(t, plan, pr)
}

func TestSeveralMandatoryDependentsShareOnePrerequisite(t *testing.T) {
	g := fakePlanGraph()
	plan := compile(t, []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0), // needs Python 2
		want(pandas, "Pandas", Must, 0, 1, 0),   // needs Python 1
		want(python, "Python", Nice, 0, 3, 0),
	}, Competency{}, g, nil)

	py := pythonPractice(t, plan)
	if py.MustTarget != 2 || py.MustMinutes != EffortMinutes(Practice, 0, 2, 100) {
		t.Fatalf("the mandatory part is the highest level mandatory work needs: %+v", py)
	}
	n := 0
	for _, s := range plan.Steps {
		if s.Skill == python {
			n++
		}
	}
	if n != 1 {
		t.Errorf("Python appears %d times", n)
	}
	checkNoDoubleCount(t, plan, project(plan))
}

func TestSharedTransitivePrerequisite(t *testing.T) {
	g := fakePlanGraph()
	g.needs[python] = []taxonomy.Prerequisite{{Skill: python, Requires: linux, Level: 1, Why: "Scripts run on a command line."}}
	plan := compile(t, []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0), // needs Python 2, which needs Linux 1
		want(linux, "Linux", Nice, 0, 3, 0),
	}, Competency{}, g, nil)

	lx, ok := plan.Step("learn:px:204:practice")
	if !ok || !lx.Must || lx.Target != 3 || lx.MustTarget != 1 {
		t.Fatalf("Linux step = %+v", lx)
	}
	py := pythonPractice(t, plan)
	if !py.Must || py.MustTarget != 0 {
		t.Errorf("Python is wholly mandatory: %+v", py)
	}
	pr := project(plan)
	if want := py.Minutes + lx.MustMinutes; pr.MandatoryLearn.Base-stepMinutes(plan, "learn:px:430:practice") != want {
		t.Errorf("mandatory = %+v", pr.MandatoryLearn)
	}
	checkNoDoubleCount(t, plan, pr)
}

func stepMinutes(p Plan, id string) int {
	s, _ := p.Step(id)
	return s.Minutes
}

func TestEvidencePartlyCoveringASharedPrerequisite(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0), // needs Python 2
		want(python, "Python", Nice, 0, 3, 0),
	}

	// Completed learning to level 1: the mandatory part starts there.
	done := forProfile(Evidence{Skill: python, Aspect: Practice, Kind: Completion, Level: 1})
	plan := compile(t, reqs, done, g, nil)
	py := pythonPractice(t, plan)
	if py.From != 1 || py.MustTarget != 2 || py.MustMinutes != EffortMinutes(Practice, 1, 2, 100) {
		t.Fatalf("Python step after completing level 1 = %+v", py)
	}
	checkNoDoubleCount(t, plan, project(plan))

	// A claim of level 2 covers what FastAPI needs: what is left is desirable only.
	claim := forProfile(Evidence{Skill: python, Aspect: Practice, Kind: SelfReport, Level: 2})
	plan = compile(t, reqs, claim, g, nil)
	py = pythonPractice(t, plan)
	if py.Must || py.MustTarget != 0 || py.From != 2 {
		t.Fatalf("Python step after claiming level 2 = %+v", py)
	}
	pr := project(plan)
	if pr.DesirableLearn.Base != py.Minutes || pr.MandatoryLearn.Base != stepMinutes(plan, "learn:px:430:practice") {
		t.Errorf("mandatory %+v, desirable %+v", pr.MandatoryLearn, pr.DesirableLearn)
	}
}

// G-01a: a failed level-3 check makes learning to level 3 restart from 0, while
// for level 2 transferred knowledge still counts and learning starts at 1. A
// nice-to-have requirement for level 3 must not move where the mandatory part,
// which needs only level 2, starts.
func TestDesirableEvidenceDoesNotMoveTheMandatoryStart(t *testing.T) {
	g := fakePlanGraph()
	g.transfers = map[taxonomy.ID][]taxonomy.Transfer{
		python: {{From: java, To: python, Aspect: "practice", MaxLevel: 2, Why: "shared ideas"}},
	}
	comp := forProfile(on(java, Evidence{Kind: SelfReport, Level: 2, Aspect: Practice}), on(python, Evidence{Kind: Fail, Level: 3, Aspect: Practice}))
	required := []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0)} // needs Python 2
	withNice := append(slices.Clone(required), want(python, "Python", Nice, 0, 3, 0))

	alone := compile(t, required, comp, g, nil)
	shared := compile(t, withNice, comp, g, nil)
	if py := pythonPractice(t, alone); py.From != 1 || py.Target != 2 || py.MustTarget != 0 {
		t.Fatalf("fixture: Python without the nice-to-have = %+v", py)
	}
	py := pythonPractice(t, shared)
	toTwo := EffortMinutes(Practice, 1, 2, 100)
	if !py.Must || py.From != 0 || py.Target != 3 || py.MustFrom != 1 || py.MustTarget != 2 || py.MustMinutes != toTwo {
		t.Fatalf("Python step = %+v", py)
	}
	if !strings.Contains(py.Reason.Text, "from level 1 to level 2") {
		t.Errorf("reason = %q", py.Reason.Text)
	}

	for _, pol := range []Policy{DefaultPolicy, {LowPercent: 73, HighPercent: 127}} {
		a := Project(Inputs{Plan: alone, Capacity: Capacity{State: NoDeadline}, Policy: pol})
		b := Project(Inputs{Plan: shared, Capacity: Capacity{State: NoDeadline}, Policy: pol})
		if a.Mandatory != b.Mandatory {
			t.Errorf("policy %+v: mandatory alone %+v, with the nice-to-have %+v", pol, a.Mandatory, b.Mandatory)
		}
		if whole := pol.estimate(py); b.DesirableLearn != whole.sub(pol.estimate(Step{Kind: StepLearn, Minutes: toTwo})) {
			t.Errorf("policy %+v: desirable %+v is not the rest of the step", pol, b.DesirableLearn)
		}
	}
	pr := project(shared)
	checkNoDoubleCount(t, shared, pr)

	// The mandatory part is levels 1 to 2, before FastAPI; the rest is levels 0
	// to 1 and 2 to 3, with the desirable work.
	var parts []ScheduleItem
	for _, it := range pr.Schedule {
		if it.Step.ID == py.ID {
			parts = append(parts, it)
		}
	}
	if len(parts) != 2 || !slices.Equal(parts[0].Levels, []LevelRange{{1, 2}}) || parts[0].Minutes != toTwo || !parts[0].Step.Must ||
		!slices.Equal(parts[1].Levels, []LevelRange{{0, 1}, {2, 3}}) || parts[1].Minutes != py.Minutes-toTwo || parts[1].Step.Must {
		t.Fatalf("schedule parts = %+v", parts)
	}
	if pr.Schedule[0].Step.ID != py.ID || pr.Schedule[1].Step.ID != "learn:px:430:practice" {
		t.Errorf("order: %v then %v", pr.Schedule[0].Step.ID, pr.Schedule[1].Step.ID)
	}

	// A deadline that the mandatory work alone fits still fits.
	limit := project(alone).Mandatory.High
	for _, p := range []Plan{alone, shared} {
		got := Project(Inputs{Plan: p, Capacity: Capacity{State: Open, Minutes: limit, WeeklyMinutes: limit}, Policy: DefaultPolicy})
		if got.Label != LabelFits {
			t.Errorf("label %q with %d minutes", got.Label, limit)
		}
	}
	if reordered := compile(t, []Requirement{withNice[1], withNice[0]}, comp, g, nil); reordered.Hash() != shared.Hash() {
		t.Error("the same requirements in another order must give the same plan")
	}
}

// A step whose mandatory part starts higher but ends at the step's target
// leaves only the lower levels desirable.
func TestSplitWithOnlyALowerDesirablePart(t *testing.T) {
	s := Step{ID: "learn:px:75:practice", Kind: StepLearn, Aspect: Practice, From: 0, Target: 2, Must: true,
		MustFrom: 1, MustTarget: 2, MustMinutes: EffortMinutes(Practice, 1, 2, 100), Minutes: EffortMinutes(Practice, 0, 2, 100)}
	pr := project(Plan{Steps: []Step{s}})
	if len(pr.Schedule) != 2 || !slices.Equal(pr.Schedule[1].Levels, []LevelRange{{0, 1}}) ||
		pr.MandatoryLearn.Base != s.MustMinutes || pr.DesirableLearn.Base != s.Minutes-s.MustMinutes {
		t.Fatalf("projection %+v, schedule %+v", pr, pr.Schedule)
	}
}

// G-01b: a check that mandatory work needs keeps the level that work needs. A
// nice-to-have requirement for a higher level waits, so an assessment that is
// used up at the higher level cannot make the mandatory check impossible.
func TestMandatoryCheckKeepsItsLevel(t *testing.T) {
	g := fakePlanGraph()
	inconclusive := func(claimed Level) Competency { // Linux: claimed, one inconclusive check at level 1
		return forProfile(on(linux, claim(claimed)), on(linux, mixed(1)))
	}
	exhausted := func(level Level) func(Step) bool {
		return func(s Step) bool { return s.Kind == StepVerify && s.Target == level }
	}
	check := func(t *testing.T, p Plan) Step {
		t.Helper()
		s, ok := p.Step("verify:px:204:practice")
		if !ok {
			t.Fatalf("no Linux check in %v", ids(p))
		}
		return s
	}
	needsLinux := want(docker, "Docker", Must, 0, 2, 0) // needs Linux 1

	t.Run("mandatory lower, desirable higher", func(t *testing.T) {
		alone := compile(t, []Requirement{needsLinux}, inconclusive(3), g, nil)
		shared := compile(t, []Requirement{needsLinux, want(linux, "Linux", Nice, 0, 3, 0)}, inconclusive(3), g, nil)
		c := check(t, shared)
		if !c.Must || c.Target != 1 || !strings.Contains(c.Reason.Text, "asks for level 3") || len(c.ServesReqs) != 0 {
			t.Fatalf("check = %+v", c)
		}
		if before := check(t, alone); before.Target != 1 || c.ID != before.ID {
			t.Fatalf("fixture: %+v", before)
		}
		capacity := Capacity{State: Open, Minutes: 10000, WeeklyMinutes: 10000}
		for name, tc := range map[string]struct {
			gone   func(Step) bool
			label  Feasibility
			limits int
		}{
			"level 3 used up": {exhausted(3), LabelFits, 0},
			"level 1 used up": {exhausted(1), LabelMayFit, 1}, // the mandatory check really cannot be closed
		} {
			for _, p := range []Plan{alone, shared} {
				pr := Project(Inputs{Plan: p, Capacity: capacity, Policy: DefaultPolicy, NoAssessment: tc.gone})
				if pr.Label != tc.label || len(pr.Limits) != tc.limits {
					t.Errorf("%s: label %q, limits %v", name, pr.Label, pr.Limits)
				}
			}
		}
		if a, b := project(alone), project(shared); a.Mandatory != b.Mandatory {
			t.Errorf("mandatory alone %+v, with the nice-to-have %+v", a.Mandatory, b.Mandatory)
		}

		// Once level 1 is settled, the nice-to-have level 3 is judged on its own,
		// exactly as without the mandatory work. Here that judgement accepts the
		// claim of level 3, as it does for any nice-to-have.
		linuxSteps := func(p Plan) []Step {
			return slices.DeleteFunc(slices.Clone(p.Steps), func(s Step) bool { return s.Skill != linux })
		}
		for _, evidence := range []Competency{
			forProfile(on(linux, claim(3)), on(linux, mixed(1)), on(linux, pass(1))),
			forProfile(on(linux, claim(1)), on(linux, mixed(3)), on(linux, pass(1))),
		} {
			later := compile(t, []Requirement{needsLinux, want(linux, "Linux", Nice, 0, 3, 0)}, evidence, g, nil)
			own := compile(t, []Requirement{want(linux, "Linux", Nice, 0, 3, 0)}, evidence, g, nil)
			got, alone := linuxSteps(later), linuxSteps(own)
			if len(got) != len(alone) || (len(got) > 0 && (got[0].ID != alone[0].ID || got[0].Target != alone[0].Target || got[0].Must)) {
				t.Errorf("after level 1 passed: %+v, on its own: %+v", got, alone)
			}
		}
	})

	t.Run("mandatory higher, desirable lower", func(t *testing.T) {
		p := compile(t, []Requirement{want(docker, "Docker", Nice, 0, 2, 0), want(linux, "Linux", Must, 0, 3, 0)}, inconclusive(3), g, nil)
		if c := check(t, p); !c.Must || c.Target != 3 || !slices.Equal(c.ServesReqs, []string{"Linux"}) || strings.Contains(c.Reason.Text, "asks for level") {
			t.Fatalf("check = %+v", c)
		}
	})

	t.Run("both desirable", func(t *testing.T) {
		p := compile(t, []Requirement{want(docker, "Docker", Nice, 0, 2, 0), want(linux, "Linux", Nice, 0, 3, 0)}, inconclusive(3), g, nil)
		if c := check(t, p); c.Must || c.Target != 3 {
			t.Fatalf("check = %+v", c)
		}
	})

	t.Run("order does not matter", func(t *testing.T) {
		reqs := []Requirement{needsLinux, want(linux, "Linux", Nice, 0, 3, 0)}
		a := compile(t, reqs, inconclusive(3), g, nil)
		b := compile(t, []Requirement{reqs[1], reqs[0]}, inconclusive(3), g, nil)
		if a.Hash() != b.Hash() {
			t.Error("the same requirements in another order must give the same plan")
		}
	})
}

func TestSplitIsDeterministicAndKeepsOlderHashes(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0), want(python, "Python", Nice, 0, 3, 0)}
	a := compile(t, reqs, Competency{}, g, nil)
	b := compile(t, []Requirement{reqs[1], reqs[0]}, Competency{}, g, nil)
	if a.Hash() != b.Hash() {
		t.Error("the same requirements in another order must give the same plan")
	}
	// A plan with no partly mandatory step serialises exactly as before the
	// fields existed, so snapshots saved by earlier versions keep their hashes.
	plain := compile(t, []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0)}, Competency{}, g, nil)
	raw, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "must_target") || strings.Contains(string(raw), "must_minutes") {
		t.Errorf("an unsplit plan must serialise as before: %s", raw)
	}
	if raw, _ := json.Marshal(a); !strings.Contains(string(raw), `"must_target":2`) {
		t.Errorf("a split plan must record its mandatory part: %s", raw)
	}
}
