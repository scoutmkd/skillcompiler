package learning

import (
	"slices"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// snapshotOf compiles reqs for comp and wraps the result as path number seq.
func snapshotOf(t *testing.T, reqs []Requirement, comp Competency, choices map[int]taxonomy.ID, seq int) (*Snapshot, Analysis) {
	t.Helper()
	g := fakePlanGraph()
	an := Analyse(reqs, comp, g, choices)
	plan, err := BuildPlan(an, comp, g)
	if err != nil {
		t.Fatal(err)
	}
	return &Snapshot{Seq: seq, Plan: plan, Hash: plan.Hash()}, an
}

func changesOf(changes []Change, kind ChangeKind) map[string]Change {
	out := map[string]Change{}
	for _, c := range changes {
		if c.Kind == kind {
			out[c.StepID] = c
		}
	}
	return out
}

func TestFirstPathHasNoDifferences(t *testing.T) {
	_, an := snapshotOf(t, []Requirement{want(sql, "SQL", Must, 0, 2, 0)}, Competency{}, nil, 1)
	if got := Diff(nil, Plan{}, an, nil); got != nil {
		t.Errorf("changes = %+v", got)
	}
}

func TestCompletedStepIsRemovedWithItsReasonAndPreserved(t *testing.T) {
	reqs := []Requirement{want(sql, "SQL", Must, 0, 2, 0), want(docker, "Docker", Must, 0, 1, 0)}
	before, _ := snapshotOf(t, reqs, Competency{}, nil, 4)

	// The developer completes the SQL step: a completion record of level 2.
	done := Evidence{ID: 1, Kind: Completion, Skill: sql, Name: "SQL", Aspect: Practice, Level: 2, Ref: CompletionRef("learn:px:92:practice", 4)}
	comp := Fold([]Evidence{done})
	after, an := snapshotOf(t, reqs, comp, nil, 5)
	changes := Diff(before, after.Plan, an, []Evidence{done})

	removed := changesOf(changes, ChangeRemoved)["learn:px:92:practice"]
	if removed.Code != "REMOVED_COMPLETED" || !strings.Contains(removed.Text, "You marked SQL") {
		t.Errorf("removal = %+v", removed)
	}
	added := changesOf(changes, ChangeAdded)["verify:px:92:practice"]
	if added.Code != "ADDED_VERIFY_COMPLETED_UNASSESSED" || !strings.Contains(added.Text, "not an assessment") {
		t.Errorf("a completed must-have needs a check: %+v", added)
	}
	kept := changesOf(changes, ChangePreserved)
	if len(kept) != 1 || kept["learn:px:92:practice"].Code != "COMPLETED_KEPT" {
		t.Errorf("preserved = %+v", kept)
	}
	if untouched := changesOf(changes, ChangeChanged); len(untouched) != 0 {
		t.Errorf("Docker did not change: %+v", untouched)
	}
}

func TestEffortChangeNamesItsInputs(t *testing.T) {
	reqs := []Requirement{want(sql, "SQL", Must, 0, 3, 0)}
	before, _ := snapshotOf(t, reqs, Competency{}, nil, 1)
	comp := forProfile(on(sql, Evidence{Kind: SelfReport, Level: 1}))
	after, an := snapshotOf(t, reqs, comp, nil, 2)

	c := changesOf(Diff(before, after.Plan, an, nil), ChangeChanged)["learn:px:92:practice"]
	if c.OldMinutes != EffortMinutes(Practice, 0, 3, 100) || c.NewMinutes != EffortMinutes(Practice, 1, 3, 100) || c.NewMinutes >= c.OldMinutes {
		t.Errorf("change = %+v", c)
	}
	if !strings.Contains(c.Text, "starting level changed from 0 to 1") {
		t.Errorf("text = %q", c.Text)
	}
}

func TestRemovalReasonsComeFromTheNewFacts(t *testing.T) {
	reqs := []Requirement{want(sql, "SQL", Must, 0, 2, 0), want(java, "Java", Must, 0, 2, 1), want(golang, "Golang", Must, 0, 2, 1)}
	before, _ := snapshotOf(t, reqs, Competency{}, map[int]taxonomy.ID{1: java}, 1)

	tests := []struct {
		name    string
		reqs    []Requirement
		comp    Competency
		choices map[int]taxonomy.ID
		step    string
		code    string
	}{
		{"requirement now excluded", []Requirement{want(sql, "SQL", NotRequired, 0, 2, 0), reqs[1], reqs[2]}, Competency{}, map[int]taxonomy.ID{1: java}, "learn:px:92:practice", "REMOVED_NOT_REQUIRED"},
		{"requirement deleted", reqs[1:], Competency{}, map[int]taxonomy.ID{1: java}, "learn:px:92:practice", "REMOVED_NOT_NEEDED"},
		{"another alternative chosen", reqs, Competency{}, map[int]taxonomy.ID{1: golang}, "learn:px:56:practice", "REMOVED_ALTERNATIVE"},
		{"a passed check supports it", reqs, forProfile(on(sql, Evidence{Kind: Pass, Level: 2})), map[int]taxonomy.ID{1: java}, "learn:px:92:practice", "REMOVED_SUPPORTED"},
		{"it is now only claimed", reqs, forProfile(on(sql, Evidence{Kind: SelfReport, Level: 2})), map[int]taxonomy.ID{1: java}, "learn:px:92:practice", "REMOVED_STATUS_CHANGED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after, an := snapshotOf(t, tt.reqs, tt.comp, tt.choices, 2)
			got := changesOf(Diff(before, after.Plan, an, nil), ChangeRemoved)[tt.step]
			if got.Code != tt.code || got.Text == "" {
				t.Errorf("removal = %+v, want code %s", got, tt.code)
			}
		})
	}
}

func TestDiffIsDeterministic(t *testing.T) {
	reqs := []Requirement{want(sql, "SQL", Must, 1, 2, 0), want(docker, "Docker", Nice, 0, 2, 0), want(python, "Python", Must, 0, 1, 0)}
	before, _ := snapshotOf(t, reqs[:1], Competency{}, nil, 1)
	after, an := snapshotOf(t, reqs, forProfile(on(sql, Evidence{Kind: SelfReport, Level: 1})), nil, 2)

	first := Diff(before, after.Plan, an, nil)
	for range 5 {
		if again := Diff(before, after.Plan, an, nil); !slices.EqualFunc(first, again, func(a, b Change) bool { return a == b }) {
			t.Fatal("the same inputs gave a different diff")
		}
	}
	kinds := []ChangeKind{}
	for _, c := range first {
		kinds = append(kinds, c.Kind)
	}
	if !slices.IsSortedFunc(kinds, func(a, b ChangeKind) int {
		rank := map[ChangeKind]int{ChangeAdded: 0, ChangeRemoved: 1, ChangeChanged: 2, ChangePreserved: 3}
		return rank[a] - rank[b]
	}) {
		t.Errorf("changes are not grouped by kind: %v", kinds)
	}
}
