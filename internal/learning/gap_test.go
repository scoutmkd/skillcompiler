package learning

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// fakeGraph supplies transfers and effort without loading the real taxonomy.
type fakeGraph struct {
	transfers map[taxonomy.ID][]taxonomy.Transfer
	effort    map[taxonomy.ID]int
}

func (f fakeGraph) Transfers(to taxonomy.ID) []taxonomy.Transfer { return f.transfers[to] }
func (f fakeGraph) EffortPercent(id taxonomy.ID) int {
	if p, ok := f.effort[id]; ok {
		return p
	}
	return 100
}

const (
	sql    taxonomy.ID = "px:92"
	python taxonomy.ID = "px:75"
	java   taxonomy.ID = "px:56"
	golang taxonomy.ID = "px:52"
	docker taxonomy.ID = "px:13"
)

func want(skill taxonomy.ID, name string, imp Importance, concept, practice Level, group int) Requirement {
	return Requirement{Skill: skill, Name: name, Concept: concept, Practice: practice, Importance: imp, Origin: Explicit, AltGroup: group}
}

// forProfile builds a competency from records for several skills at once.
func forProfile(records ...Evidence) Competency {
	for i := range records {
		records[i].ID = int64(i + 1)
		withRef(&records[i])
		if records[i].Aspect == "" {
			records[i].Aspect = Practice
		}
	}
	return Fold(records)
}

func on(skill taxonomy.ID, e Evidence) Evidence { e.Skill = skill; return e }

func gapOf(t *testing.T, an Analysis, skill taxonomy.ID) ReqGap {
	t.Helper()
	g, ok := an.Gap(skill)
	if !ok {
		t.Fatalf("no analysis for %s", skill)
	}
	return g
}

func TestOnlyConfirmedRequirementsProduceWork(t *testing.T) {
	reqs := []Requirement{
		want(sql, "SQL", Must, 2, 2, 0),
		want(python, "Python", NotRequired, 2, 2, 0),
		want(docker, "Docker", Unconfirmed, 2, 2, 0),
	}
	an := Analyse(reqs, Competency{}, fakeGraph{}, nil)

	if g := gapOf(t, an, sql); g.Role != RoleRequired || g.Status != StatusMissing || g.Minutes == 0 {
		t.Errorf("SQL = %+v", g)
	}
	for skill, status := range map[taxonomy.ID]Status{python: StatusExcluded, docker: StatusUndecided} {
		g := gapOf(t, an, skill)
		if g.Status != status || g.Minutes != 0 || len(g.Aspects) != 0 {
			t.Errorf("%s = %+v: it must not produce work", skill, g)
		}
	}
}

func TestSeparateAspectLevels(t *testing.T) {
	comp := forProfile(
		on(sql, Evidence{Kind: Pass, Level: 3, Aspect: Concept}),
		on(sql, Evidence{Kind: SelfReport, Level: 1, Aspect: Practice}),
	)
	g := gapOf(t, Analyse([]Requirement{want(sql, "SQL", Must, 3, 2, 0)}, comp, fakeGraph{}, nil), sql)

	if len(g.Aspects) != 2 {
		t.Fatalf("aspects = %d", len(g.Aspects))
	}
	if concept := g.Aspects[0]; concept.Aspect != Concept || concept.Verdict.Status != StatusSupported {
		t.Errorf("concept = %+v", concept.Verdict)
	}
	if practice := g.Aspects[1]; practice.Aspect != Practice || practice.Verdict.Status != StatusPartial || practice.Verdict.From != 1 {
		t.Errorf("practice = %+v", practice.Verdict)
	}
	if g.Status != StatusPartial {
		t.Errorf("a requirement takes the status of its weakest aspect, got %s", g.Status)
	}
}

func TestNoTargetLevel(t *testing.T) {
	g := gapOf(t, Analyse([]Requirement{want(sql, "SQL", Must, 0, 0, 0)}, Competency{}, fakeGraph{}, nil), sql)
	if g.Status != StatusNoTarget {
		t.Errorf("status = %s", g.Status)
	}
}

func javaOrGo() []Requirement {
	return []Requirement{want(java, "Java", Must, 2, 2, 1), want(golang, "Golang", Must, 2, 2, 1)}
}

func TestAlternativeGroups(t *testing.T) {
	tests := []struct {
		name       string
		comp       Competency
		choices    map[int]taxonomy.ID
		groupRoute Route
		javaRoute  Route
		goRoute    Route
	}{
		{
			name:       "either satisfies the group",
			comp:       forProfile(on(golang, Evidence{Kind: Pass, Level: 2}), on(golang, Evidence{Kind: Pass, Level: 2, Aspect: Concept})),
			groupRoute: RouteSatisfied, javaRoute: RouteNotNeeded, goRoute: RouteSatisfied,
		},
		{
			name:       "equal effort is not decided for the developer",
			comp:       Competency{},
			groupRoute: RoutePending, javaRoute: RoutePending, goRoute: RoutePending,
		},
		{
			name:       "the developer's choice applies",
			comp:       Competency{},
			choices:    map[int]taxonomy.ID{1: java},
			groupRoute: RouteChosen, javaRoute: RouteChosen, goRoute: RouteNotNeeded,
		},
		{
			name: "clearly less work is suggested, not silently imposed",
			comp: forProfile(on(java, Evidence{Kind: SelfReport, Level: 2}), on(java, Evidence{Kind: SelfReport, Level: 2, Aspect: Concept})),
			// Java needs only verification, Go needs learning.
			groupRoute: RouteSuggested, javaRoute: RouteSuggested, goRoute: RouteNotNeeded,
		},
		{
			name:       "a choice that is not a member is ignored",
			comp:       Competency{},
			choices:    map[int]taxonomy.ID{1: python},
			groupRoute: RoutePending, javaRoute: RoutePending, goRoute: RoutePending,
		},
		{
			name:       "a supported alternative wins over a different choice",
			comp:       forProfile(on(golang, Evidence{Kind: Pass, Level: 2}), on(golang, Evidence{Kind: Pass, Level: 2, Aspect: Concept})),
			choices:    map[int]taxonomy.ID{1: java},
			groupRoute: RouteSatisfied, javaRoute: RouteNotNeeded, goRoute: RouteSatisfied,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			an := Analyse(javaOrGo(), tt.comp, fakeGraph{}, tt.choices)
			if len(an.Groups) != 1 || an.Groups[0].Route != tt.groupRoute {
				t.Fatalf("groups = %+v, want route %s", an.Groups, tt.groupRoute)
			}
			if an.Groups[0].Note == "" {
				t.Error("a group must explain how it was resolved")
			}
			if got := gapOf(t, an, java).Route; got != tt.javaRoute {
				t.Errorf("Java route = %s, want %s", got, tt.javaRoute)
			}
			if got := gapOf(t, an, golang).Route; got != tt.goRoute {
				t.Errorf("Go route = %s, want %s", got, tt.goRoute)
			}
		})
	}
}

func TestAlternativesAreNotRequiredTogether(t *testing.T) {
	// Only one alternative may be on the path at a time.
	an := Analyse(javaOrGo(), Competency{}, fakeGraph{}, map[int]taxonomy.ID{1: golang})
	onPath := 0
	for _, g := range an.Reqs {
		if g.Route.OnPath() {
			onPath++
		}
	}
	if onPath != 1 {
		t.Errorf("%d alternatives on the path, want 1", onPath)
	}
}

func TestLoneAlternativeGroupBehavesAsSingleRequirement(t *testing.T) {
	reqs := []Requirement{want(java, "Java", Must, 2, 2, 1), want(golang, "Golang", NotRequired, 2, 2, 1)}
	an := Analyse(reqs, Competency{}, fakeGraph{}, nil)
	if len(an.Groups) != 0 {
		t.Errorf("groups = %+v, an excluded member must not form a group", an.Groups)
	}
	if g := gapOf(t, an, java); g.Route != RouteSolo || !g.Route.OnPath() {
		t.Errorf("Java route = %s", g.Route)
	}
}

func TestGroupWithARequiredMemberIsRequired(t *testing.T) {
	reqs := []Requirement{want(java, "Java", Must, 2, 2, 1), want(golang, "Golang", Nice, 2, 2, 1)}
	comp := forProfile(on(golang, Evidence{Kind: SelfReport, Level: 2}), on(golang, Evidence{Kind: SelfReport, Level: 2, Aspect: Concept}))
	an := Analyse(reqs, comp, fakeGraph{}, nil)
	g := gapOf(t, an, golang)
	if !g.Must || g.Aspects[0].Verdict.Action != ActionVerify {
		t.Errorf("a claimed alternative in a required group needs verification: %+v", g.Aspects[0].Verdict)
	}
}

func TestTransferableKnowledgeShortensButNeverSupports(t *testing.T) {
	graph := fakeGraph{transfers: map[taxonomy.ID][]taxonomy.Transfer{
		golang: {{From: java, To: golang, Aspect: "concept", MaxLevel: 2, Why: "shared ideas"}},
	}}
	comp := forProfile(on(java, Evidence{Kind: Pass, Level: 3, Aspect: Concept}))
	g := gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, 3, 0, 0)}, comp, graph, nil), golang)

	v := g.Aspects[0].Verdict
	if v.Status != StatusTransferable || v.From != 2 || v.Credit.Basis != "assessed" || v.Credit.From != java {
		t.Errorf("verdict = %+v", v)
	}
	if v.Action != ActionLearn {
		t.Error("transferable knowledge is a starting point: learning is still needed")
	}

	// Self-reported knowledge transfers too, but is labelled as such.
	comp = forProfile(on(java, Evidence{Kind: SelfReport, Level: 3, Aspect: Concept}))
	v = gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, 3, 0, 0)}, comp, graph, nil), golang).Aspects[0].Verdict
	if v.Credit.Basis != "self-reported" {
		t.Errorf("basis = %q", v.Credit.Basis)
	}

	// The practice aspect has no such transfer.
	comp = forProfile(on(java, Evidence{Kind: Pass, Level: 3}))
	v = gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, 0, 2, 0)}, comp, graph, nil), golang).Aspects[0].Verdict
	if v.Status != StatusMissing {
		t.Errorf("practice status = %s, concept evidence must not transfer to practice", v.Status)
	}
}

func TestAnalysisIgnoresInputOrder(t *testing.T) {
	reqs := append(javaOrGo(),
		want(sql, "SQL", Must, 2, 2, 0),
		want(docker, "Docker", Nice, 1, 1, 0),
		want(python, "Python", NotRequired, 0, 0, 0),
	)
	comp := forProfile(on(sql, Evidence{Kind: SelfReport, Level: 2}), on(docker, Evidence{Kind: Completion, Level: 1}))
	base := summary(Analyse(reqs, comp, fakeGraph{}, nil))

	rng := rand.New(rand.NewPCG(7, 8))
	for range 30 {
		shuffled := slices.Clone(reqs)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := summary(Analyse(shuffled, comp, fakeGraph{}, nil)); !slices.Equal(got, base) {
			t.Fatalf("order changed the analysis:\n%v\n%v", got, base)
		}
	}
}

func summary(an Analysis) []string {
	var out []string
	for _, g := range an.Reqs {
		out = append(out, string(g.Req.Skill)+" "+string(g.Role)+" "+string(g.Status)+" "+string(g.Route))
	}
	return out
}

// Review finding: related knowledge must never cover the whole target, or the
// path would hold a "learn" step with nothing to learn, and an alternative
// would look free only because of an unverified transfer.
func TestTransferNeverReachesTheTarget(t *testing.T) {
	graph := fakeGraph{transfers: map[taxonomy.ID][]taxonomy.Transfer{
		golang: {{From: java, To: golang, Aspect: "concept", MaxLevel: 2, Why: "shared ideas"}},
	}}
	comp := forProfile(on(java, Evidence{Kind: Pass, Level: 3, Aspect: Concept}))

	for target := Level(1); target <= 3; target++ {
		v := gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, target, 0, 0)}, comp, graph, nil), golang).Aspects[0].Verdict
		if v.Action != ActionLearn || v.From >= target {
			t.Errorf("target %d: verdict %+v leaves nothing to learn", target, v)
		}
	}
	// Target 2 is credited with level 1 only; target 1 gets no credit at all.
	v := gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, 2, 0, 0)}, comp, graph, nil), golang).Aspects[0].Verdict
	if v.Status != StatusTransferable || v.From != 1 {
		t.Errorf("target 2: %+v", v)
	}
	v = gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, 1, 0, 0)}, comp, graph, nil), golang).Aspects[0].Verdict
	if v.Status != StatusMissing {
		t.Errorf("target 1: %+v", v)
	}
}

// Review finding: a failed check on the source must limit what transfers.
func TestTransferIsLimitedByAFailedSourceCheck(t *testing.T) {
	graph := fakeGraph{transfers: map[taxonomy.ID][]taxonomy.Transfer{
		golang: {{From: java, To: golang, Aspect: "concept", MaxLevel: 2, Why: "shared ideas"}},
	}}
	comp := forProfile(
		on(java, Evidence{Kind: SelfReport, Level: 3, Aspect: Concept}),
		on(java, Evidence{Kind: Fail, Level: 2, Aspect: Concept}),
	)
	v := gapOf(t, Analyse([]Requirement{want(golang, "Golang", Must, 3, 0, 0)}, comp, graph, nil), golang).Aspects[0].Verdict
	if v.From > 1 {
		t.Errorf("credit %d ignores the failed Java check", v.From)
	}
}
