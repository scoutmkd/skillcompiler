package learning

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// These tests cover audit finding G-01: a prerequisite shared by mandatory and
// desirable work is mandatory only up to the level the mandatory work needs.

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
