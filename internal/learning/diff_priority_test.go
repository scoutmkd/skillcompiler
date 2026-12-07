package learning

import (
	"strings"
	"testing"
)

// Audit finding G-05: a saved version whose steps differ only in priority or in
// what they wait for still says what changed.

func diffOf(t *testing.T, before, after []Requirement, comp Competency) []Change {
	t.Helper()
	g := fakePlanGraph()
	old := compile(t, before, comp, g, nil)
	an := Analyse(after, comp, g, nil)
	now, err := BuildPlan(an, comp, g)
	if err != nil {
		t.Fatal(err)
	}
	if old.Hash() == now.Hash() {
		t.Fatal("fixture needs two different plans")
	}
	return Diff(&Snapshot{Seq: 1, Plan: old, Hash: old.Hash()}, now, an, nil)
}

func change(changes []Change, id string) (Change, bool) {
	for _, c := range changes {
		if c.StepID == id {
			return c, true
		}
	}
	return Change{}, false
}

func TestDiffReportsAPriorityChange(t *testing.T) {
	changes := diffOf(t,
		[]Requirement{want(sql, "SQL", Must, 0, 2, 0)},
		[]Requirement{want(sql, "SQL", Nice, 0, 2, 0)}, Competency{})
	c, ok := change(changes, "learn:px:92:practice")
	if !ok || c.Code != "PRIORITY_CHANGED" || !strings.Contains(c.Text, "now nice to have") {
		t.Errorf("changes = %+v", changes)
	}
}

func TestDiffReportsAPartlyMandatoryStep(t *testing.T) {
	changes := diffOf(t,
		[]Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0), want(python, "Python", Must, 0, 3, 0)},
		[]Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0), want(python, "Python", Nice, 0, 3, 0)}, Competency{})
	c, ok := change(changes, "learn:px:75:practice")
	if !ok || c.Code != "PRIORITY_CHANGED" || !strings.Contains(c.Text, "required to level 2 and nice to have to level 3") {
		t.Errorf("changes = %+v", changes)
	}
}

func TestDiffReportsAPrerequisiteChange(t *testing.T) {
	// FastAPI needs Python 2. Claiming Python 2 removes the Python step, so
	// FastAPI no longer waits for it; a Python 3 requirement keeps a Python step
	// on the path in both versions without FastAPI depending on it.
	reqs := []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0), want(python, "Python", Must, 0, 3, 0)}
	g := fakePlanGraph()
	old := compile(t, reqs, Competency{}, g, nil)
	claim := forProfile(Evidence{Skill: python, Aspect: Practice, Kind: SelfReport, Level: 2})
	an := Analyse(reqs, claim, g, nil)
	now, err := BuildPlan(an, claim, g)
	if err != nil {
		t.Fatal(err)
	}
	changes := Diff(&Snapshot{Seq: 1, Plan: old, Hash: old.Hash()}, now, an, nil)
	c, ok := change(changes, "learn:px:430:practice")
	if !ok || c.Code != "PREREQUISITES_CHANGED" || !strings.Contains(c.Text, "no longer waits") {
		t.Errorf("changes = %+v", changes)
	}
}

// Audit finding G-06: the route suggestion says its figure leaves prerequisites out.
func TestRouteSuggestionSaysItComparesTheSkillAlone(t *testing.T) {
	g := fakePlanGraph()
	an := Analyse([]Requirement{
		want(fastapi, "FastAPI", Must, 1, 0, 1), // needs Python, which the figure leaves out
		want(golang, "Golang", Must, 2, 0, 1),
	}, Competency{}, g, nil)
	if len(an.Groups) != 1 || an.Groups[0].Route != RouteSuggested || !strings.Contains(an.Groups[0].Note, "not counting any prerequisites") {
		t.Errorf("groups = %+v", an.Groups)
	}
}
