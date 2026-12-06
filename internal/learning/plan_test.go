package learning

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// planGraph is a small fake taxonomy for planner tests.
type planGraph struct {
	fakeGraph
	names map[taxonomy.ID]string
	needs map[taxonomy.ID][]taxonomy.Prerequisite
}

func (g planGraph) Lookup(id taxonomy.ID) (taxonomy.Skill, bool) {
	name, ok := g.names[id]
	return taxonomy.Skill{ID: id, Name: name}, ok
}
func (g planGraph) Prerequisites(id taxonomy.ID) []taxonomy.Prerequisite { return g.needs[id] }
func (g planGraph) Activity(taxonomy.ID, string, int) (taxonomy.Activity, bool) {
	return taxonomy.Activity{}, false
}

const (
	fastapi taxonomy.ID = "px:430"
	pandas  taxonomy.ID = "px:173"
	linux   taxonomy.ID = "px:204"
)

func fakePlanGraph() planGraph {
	return planGraph{
		names: map[taxonomy.ID]string{sql: "SQL", python: "Python", java: "Java", golang: "Golang", docker: "Docker", fastapi: "FastAPI", pandas: "Pandas", linux: "Linux"},
		needs: map[taxonomy.ID][]taxonomy.Prerequisite{
			fastapi: {{Skill: fastapi, Requires: python, Level: 2, Why: "FastAPI is written in Python."}},
			pandas:  {{Skill: pandas, Requires: python, Level: 1, Why: "Pandas is a Python library."}},
			docker:  {{Skill: docker, Requires: linux, Level: 1, Why: "Containers need a command line."}},
		},
	}
}

func compile(t *testing.T, reqs []Requirement, comp Competency, g PlanGraph, choices map[int]taxonomy.ID) Plan {
	t.Helper()
	plan, err := BuildPlan(Analyse(reqs, comp, g, choices), comp, g)
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	return plan
}

func ids(p Plan) []string {
	out := make([]string, len(p.Steps))
	for i, s := range p.Steps {
		out[i] = s.ID
	}
	return out
}

func indexOf(t *testing.T, p Plan, id string) int {
	t.Helper()
	i := slices.Index(ids(p), id)
	if i < 0 {
		t.Fatalf("step %s not in %v", id, ids(p))
	}
	return i
}

func TestPrerequisitesPrecedeDependents(t *testing.T) {
	g := fakePlanGraph()
	plan := compile(t, []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0)}, Competency{}, g, nil)

	py, api := indexOf(t, plan, "learn:px:75:practice"), indexOf(t, plan, "learn:px:430:practice")
	if py >= api {
		t.Errorf("Python (%d) must come before FastAPI (%d): %v", py, api, ids(plan))
	}
	step, _ := plan.Step("learn:px:430:practice")
	if len(step.Prereqs) != 1 || step.Prereqs[0].StepID != "learn:px:75:practice" || step.Prereqs[0].Level != 2 {
		t.Errorf("prereqs = %+v", step.Prereqs)
	}
	pyStep, _ := plan.Step("learn:px:75:practice")
	if pyStep.Reason.Code != "PREREQUISITE" || !strings.Contains(pyStep.Reason.Text, "FastAPI") || pyStep.Target != 2 {
		t.Errorf("Python step = %+v", pyStep)
	}
}

func TestSharedPrerequisiteAppearsOnceAtTheHighestTarget(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0), // needs Python 2
		want(pandas, "Pandas", Nice, 0, 1, 0),   // needs Python 1
		want(python, "Python", Must, 0, 3, 0),   // asks for Python 3 directly
	}
	plan := compile(t, reqs, Competency{}, g, nil)

	count := 0
	for _, s := range plan.Steps {
		if s.Skill == python && s.Aspect == Practice {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Python practice appears %d times: %v", count, ids(plan))
	}
	step, _ := plan.Step("learn:px:75:practice")
	if step.Target != 3 || step.Minutes != EffortMinutes(Practice, 0, 3, 100) {
		t.Errorf("merged step = %+v", step)
	}
	if want := []string{"Python"}; !slices.Equal(step.ServesReqs, want) {
		t.Errorf("serves = %v", step.ServesReqs)
	}
	if !strings.Contains(step.Reason.Text, "also a prerequisite for FastAPI and Pandas") {
		t.Errorf("reason = %q", step.Reason.Text)
	}
}

func TestExistingKnowledgeAvoidsUnnecessaryLearning(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{want(fastapi, "FastAPI", Nice, 0, 2, 0), want(sql, "SQL", Must, 0, 2, 0)}

	// Assessed Python covers the prerequisite; a passed check covers SQL.
	comp := forProfile(
		on(python, Evidence{Kind: Pass, Level: 2}),
		on(sql, Evidence{Kind: Pass, Level: 2}),
	)
	plan := compile(t, reqs, comp, g, nil)
	if got := ids(plan); !slices.Equal(got, []string{"learn:px:430:practice"}) {
		t.Errorf("steps = %v", got)
	}
	step, _ := plan.Step("learn:px:430:practice")
	if len(step.Prereqs) != 1 || step.Prereqs[0].StepID != "" || step.Prereqs[0].State != "supported by assessment" {
		t.Errorf("prereqs = %+v", step.Prereqs)
	}

	// A claimed prerequisite is accepted, and labelled as only claimed.
	comp = forProfile(on(python, Evidence{Kind: SelfReport, Level: 3}))
	step, _ = compile(t, reqs[:1], comp, g, nil).Step("learn:px:430:practice")
	if step.Prereqs[0].StepID != "" || step.Prereqs[0].State != "self-reported, not assessed" {
		t.Errorf("claimed prerequisite = %+v", step.Prereqs[0])
	}

	// Existing partial knowledge only plans the remaining levels.
	comp = forProfile(on(sql, Evidence{Kind: SelfReport, Level: 1}))
	step, _ = compile(t, reqs[1:], comp, g, nil).Step("learn:px:92:practice")
	if step.From != 1 || step.Minutes != EffortMinutes(Practice, 1, 2, 100) {
		t.Errorf("partial step = %+v", step)
	}
}

func TestClaimedMustHavesGetVerificationSteps(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{want(sql, "SQL", Must, 0, 2, 0), want(docker, "Docker", Nice, 0, 2, 0)}
	comp := forProfile(on(sql, Evidence{Kind: SelfReport, Level: 3}), on(docker, Evidence{Kind: SelfReport, Level: 2}), on(linux, Evidence{Kind: SelfReport, Level: 1}))
	plan := compile(t, reqs, comp, g, nil)

	if got := ids(plan); !slices.Equal(got, []string{"verify:px:92:practice"}) {
		t.Fatalf("steps = %v: a claimed nice-to-have needs none, a claimed must-have needs a check", got)
	}
	v := plan.Steps[0]
	if v.Kind != StepVerify || v.Minutes != VerifyMinutes || v.Reason.Code != "VERIFY_SELF_REPORTED" || len(v.Needs()) != 0 {
		t.Errorf("verify step = %+v", v)
	}
}

func TestOrderingPutsChecksFirstThenRequiredThenNice(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{
		want(docker, "Docker", Nice, 0, 1, 0),
		want(sql, "SQL", Must, 0, 2, 0),
		want(java, "Java", Must, 0, 1, 0),
		want(python, "Python", Must, 0, 2, 0),
	}
	comp := forProfile(on(java, Evidence{Kind: SelfReport, Level: 2}))
	plan := compile(t, reqs, comp, g, nil)

	want := []string{"verify:px:56:practice", "learn:px:75:practice", "learn:px:92:practice", "learn:px:204:practice", "learn:px:13:practice"}
	if got := ids(plan); !slices.Equal(got, want) {
		t.Errorf("order = %v\nwant    %v", got, want)
	}
}

func TestAlternativesDoNotDuplicateLearning(t *testing.T) {
	g := fakePlanGraph()
	reqs := javaOrGo()

	pending := compile(t, reqs, Competency{}, g, nil)
	if len(pending.Steps) != 0 || len(pending.Pending) != 1 || pending.Pending[0].Group != 1 {
		t.Errorf("an unresolved group must plan nothing and ask: %+v", pending)
	}

	chosen := compile(t, reqs, Competency{}, g, map[int]taxonomy.ID{1: golang})
	if got := ids(chosen); !slices.Equal(got, []string{"learn:px:52:concept", "learn:px:52:practice"}) || len(chosen.Pending) != 0 {
		t.Errorf("chosen route steps = %v", got)
	}

	// Already able to do one: nothing at all is planned for the group.
	comp := forProfile(
		on(java, Evidence{Kind: Pass, Level: 2}),
		on(java, Evidence{Kind: Pass, Level: 2, Aspect: Concept}),
	)
	if done := compile(t, reqs, comp, g, nil); len(done.Steps) != 0 {
		t.Errorf("a satisfied group produced %v", ids(done))
	}
}

func TestExcludedAndUnconfirmedRequirementsPlanNothing(t *testing.T) {
	reqs := []Requirement{want(python, "Python", NotRequired, 2, 2, 0), want(sql, "SQL", Unconfirmed, 2, 2, 0)}
	if plan := compile(t, reqs, Competency{}, fakePlanGraph(), nil); len(plan.Steps) != 0 {
		t.Errorf("steps = %v", ids(plan))
	}
}

func TestCyclesAndInvalidRelationshipsAreReported(t *testing.T) {
	cycle := func(from, to taxonomy.ID) planGraph {
		g := fakePlanGraph()
		g.needs = map[taxonomy.ID][]taxonomy.Prerequisite{
			python: {{Skill: python, Requires: sql, Level: 1}},
			sql:    {{Skill: sql, Requires: python, Level: 1}},
		}
		return g
	}
	self := fakePlanGraph()
	self.needs = map[taxonomy.ID][]taxonomy.Prerequisite{python: {{Skill: python, Requires: python, Level: 1}}}
	unknown := fakePlanGraph()
	unknown.needs = map[taxonomy.ID][]taxonomy.Prerequisite{python: {{Skill: python, Requires: "px:9999", Level: 1}}}
	badLevel := fakePlanGraph()
	badLevel.needs = map[taxonomy.ID][]taxonomy.Prerequisite{python: {{Skill: python, Requires: sql, Level: 7}}}

	tests := []struct {
		name  string
		graph planGraph
		want  error
	}{
		{"two skills in a loop", cycle(python, sql), ErrPrerequisiteCycle},
		{"a skill that needs itself", self, ErrPrerequisiteCycle},
		{"an unknown prerequisite", unknown, ErrInvalidGraph},
		{"a level out of range", badLevel, ErrInvalidGraph},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs := []Requirement{want(python, "Python", Must, 0, 2, 0)}
			_, err := BuildPlan(Analyse(reqs, Competency{}, tt.graph, nil), Competency{}, tt.graph)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestIdenticalAndShuffledInputsGiveIdenticalPlans(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{
		want(fastapi, "FastAPI", Must, 1, 2, 0), want(pandas, "Pandas", Nice, 0, 1, 0),
		want(docker, "Docker", Nice, 1, 2, 0), want(sql, "SQL", Must, 0, 2, 0),
		want(java, "Java", Must, 1, 2, 1), want(golang, "Golang", Must, 1, 2, 1),
	}
	comp := forProfile(on(sql, Evidence{Kind: SelfReport, Level: 3}), on(linux, Evidence{Kind: Completion, Level: 1}))
	choices := map[int]taxonomy.ID{1: golang}
	want := compile(t, reqs, comp, g, choices).Hash()
	if want == "" || compile(t, reqs, comp, g, choices).Hash() != want {
		t.Fatal("the same input must give the same plan")
	}

	rng := rand.New(rand.NewPCG(3, 4))
	for range 50 {
		shuffled := slices.Clone(reqs)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := compile(t, shuffled, comp, g, choices).Hash(); got != want {
			t.Fatalf("input order changed the plan")
		}
	}
}

func TestStepIdentityIsStableWhileTheTargetChanges(t *testing.T) {
	g := fakePlanGraph()
	low := compile(t, []Requirement{want(sql, "SQL", Must, 0, 1, 0)}, Competency{}, g, nil)
	high := compile(t, []Requirement{want(sql, "SQL", Must, 0, 3, 0)}, Competency{}, g, nil)
	if !slices.Equal(ids(low), ids(high)) || low.Steps[0].Target == high.Steps[0].Target {
		t.Errorf("ids %v and %v, targets %d and %d", ids(low), ids(high), low.Steps[0].Target, high.Steps[0].Target)
	}
}

func TestParentSkillsAreNeverPrerequisites(t *testing.T) {
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	// Next.js has the parent Node.js and, in the overlay, the prerequisite React.js.
	reqs := []Requirement{want("px:113", "Next.js", Must, 0, 2, 0)}
	plan := compile(t, reqs, Competency{}, tax, nil)
	for _, s := range plan.Steps {
		if s.Skill == "px:33" {
			t.Errorf("Node.js, the parent, was planned: %v", ids(plan))
		}
	}
	if indexOf(t, plan, "learn:px:7:practice") > indexOf(t, plan, "learn:px:9:practice") ||
		indexOf(t, plan, "learn:px:9:practice") > indexOf(t, plan, "learn:px:113:practice") {
		t.Errorf("JavaScript, React, Next.js out of order: %v", ids(plan))
	}
}

func TestEveryStepIsActionable(t *testing.T) {
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	var reqs []Requirement
	for _, s := range tax.Skills() {
		reqs = append(reqs, want(s.ID, s.Name, Nice, 3, 3, 0))
	}
	// Plan each skill alone: a few thousand steps cover every template.
	for _, r := range reqs {
		plan, err := BuildPlan(Analyse([]Requirement{r}, Competency{}, tax, nil), Competency{}, tax)
		if err != nil {
			t.Fatalf("%s: %v", r.Name, err)
		}
		for _, s := range plan.Steps {
			text := strings.ToLower(s.Activity)
			switch {
			case s.Activity == "" || s.Outcome == "" || s.Show == "" || s.Reason.Text == "" || s.Reason.Code == "":
				t.Fatalf("%s is missing text: %+v", s.ID, s)
			case strings.HasPrefix(text, "learn "):
				t.Fatalf("%s is a generic instruction: %q", s.ID, s.Activity)
			case strings.Contains(text, "http://") || strings.Contains(text, "https://") || strings.Contains(text, "www."):
				t.Fatalf("%s contains a link: %q", s.ID, s.Activity)
			case s.Minutes <= 0:
				t.Fatalf("%s has no estimate", s.ID)
			}
		}
	}
}

func TestCuratedActivityIsUsedWhereItExists(t *testing.T) {
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	plan := compile(t, []Requirement{want(golang, "Golang", Must, 0, 2, 0), want(docker, "Docker", Must, 0, 2, 0), want("px:10", "Vue.js", Nice, 0, 2, 0)}, Competency{}, tax, nil)
	curated := map[string]bool{}
	for _, s := range plan.Steps {
		curated[s.ID] = s.Curated
	}
	if !curated["learn:px:52:practice"] || !curated["learn:px:13:practice"] || curated["learn:px:10:practice"] {
		t.Errorf("curated flags = %v", curated)
	}
}

// Review finding: a skill that is not in the graph (a custom requirement) must
// still produce a step when it is asked for directly.
func TestCustomSkillCanBePlanned(t *testing.T) {
	g := fakePlanGraph()
	rust := taxonomy.ID("x:rust")
	plan := compile(t, []Requirement{want(rust, "Rust", Must, 0, 2, 0)}, Competency{}, g, nil)
	step, ok := plan.Step("learn:x:rust:practice")
	if !ok || step.Name != "Rust" || step.Target != 2 || step.Minutes == 0 {
		t.Errorf("custom skill step = %+v, steps %v", step, ids(plan))
	}

	// A prerequisite edge that names an unknown skill is still an error.
	g.needs[fastapi] = []taxonomy.Prerequisite{{Skill: fastapi, Requires: "x:missing", Level: 1, Why: "broken"}}
	_, err := BuildPlan(Analyse([]Requirement{want(fastapi, "FastAPI", Must, 0, 1, 0)}, Competency{}, g, nil), Competency{}, g)
	if !errors.Is(err, ErrInvalidGraph) {
		t.Errorf("unknown prerequisite: %v", err)
	}
}

// A prerequisite is never silently satisfied by contradictory evidence: a
// conflicting, re-learnt or inconclusive prerequisite gets a check first, while
// a plain claim is accepted as a labelled planning assumption.
func TestPrerequisiteWithDoubtfulEvidenceIsCheckedFirst(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0)}
	for name, tc := range map[string]struct {
		evidence  []Evidence
		wantCheck bool
		state     string
	}{
		"claimed":      {[]Evidence{on(python, claim(2))}, false, "self-reported, not assessed"},
		"supported":    {[]Evidence{on(python, pass(2))}, false, "supported by assessment"},
		"conflicting":  {[]Evidence{on(python, pass(2)), on(python, fail(1))}, true, "Conflicting evidence: a check comes first"},
		"inconclusive": {[]Evidence{on(python, claim(2)), on(python, mixed(2))}, true, "Inconclusive check: a check comes first"},
		"re-learnt":    {[]Evidence{on(python, claim(2)), on(python, fail(2)), on(python, done(2))}, true, "Awaiting re-check: a check comes first"},
	} {
		t.Run(name, func(t *testing.T) {
			plan := compile(t, reqs, forProfile(tc.evidence...), g, nil)
			api, ok := plan.Step("learn:px:430:practice")
			if !ok || len(api.Prereqs) != 1 {
				t.Fatalf("plan %v, prereqs %+v", ids(plan), api.Prereqs)
			}
			p := api.Prereqs[0]
			if p.State != tc.state {
				t.Errorf("state = %q, want %q", p.State, tc.state)
			}
			check, has := plan.Step("verify:px:75:practice")
			if has != tc.wantCheck {
				t.Fatalf("check on the path = %v, want %v: %v", has, tc.wantCheck, ids(plan))
			}
			if !has {
				return
			}
			if p.StepID != check.ID || indexOf(t, plan, check.ID) > indexOf(t, plan, api.ID) {
				t.Errorf("the dependent does not wait for the check: %v", ids(plan))
			}
			if !check.Must || check.Target != 2 || !strings.Contains(check.Reason.Text, "prerequisite of FastAPI") {
				t.Errorf("check = %+v", check)
			}
		})
	}
}

// A requirement's own check and a prerequisite check on the same skill are one
// step: mandatory if either is, at the higher target, with the requirement's reason.
func TestPrerequisiteCheckMergesWithTheRequirementsOwnCheck(t *testing.T) {
	g := fakePlanGraph()
	comp := forProfile(on(python, pass(2)), on(python, fail(1)), on(python, claim(3)))
	reqs := []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0), want(python, "Python", Nice, 0, 1, 0)}
	plan := compile(t, reqs, comp, g, nil)
	check, ok := plan.Step("verify:px:75:practice")
	if !ok || !check.Must || check.Target != 2 || strings.HasPrefix(check.Reason.Code, "VERIFY_PREREQ_") || len(check.ServesReqs) != 1 {
		t.Errorf("merged check = %+v (%v)", check, ids(plan))
	}
}
