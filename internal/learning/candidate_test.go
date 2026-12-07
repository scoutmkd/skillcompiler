package learning

import (
	"errors"
	"fmt"
	"testing"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// These candidates are hand-written fixtures. They test what the code does with
// a proposal, not whether a model reads negation or alternatives correctly.

const jobText = `Senior engineer. You need strong SQL.
Python experience is not required.
You have built services in Java or Go.
Docker is a nice to have. Our founder once used PHP.`

func catalogue(t *testing.T) *taxonomy.Taxonomy {
	t.Helper()
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	return tax
}

func candidate(id, importance, quote string, group int) Candidate {
	return Candidate{SkillID: id, Concept: 2, Practice: 2, Importance: importance, Origin: "explicit", Quote: quote, AltGroup: group}
}

func TestBuildKeepsNegationOptionalAndAlternatives(t *testing.T) {
	reqs, _, err := Build([]Candidate{
		candidate("px:92", "must", "You need strong SQL.", 0),
		candidate("px:75", "not_required", "Python experience is not required.", 0),
		candidate("px:56", "must", "services in Java or Go", 1),
		candidate("px:52", "must", "services in Java or Go", 1),
		candidate("px:13", "nice", "Docker is a nice to have.", 0),
	}, jobText, catalogue(t))
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, r := range reqs {
		got[r.Name] = fmt.Sprintf("%s/%s/%d", r.Importance, r.Origin, r.AltGroup)
	}
	want := map[string]string{
		"SQL":    "must/explicit/0",
		"Python": "not_required/explicit/0",
		"Java":   "must/explicit/1",
		"Golang": "must/explicit/1",
		"Docker": "nice/explicit/0",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestBuildQuoteChecks(t *testing.T) {
	tests := []struct {
		name, quote string
		origin      Origin
		kept        bool
	}{
		{"exact", "You need strong SQL.", Explicit, true},
		{"case and spacing differ", "you  NEED strong\nsql", Explicit, true},
		{"invented", "SQL is mandatory for this role", Inferred, false},
		{"too short to mean anything", "a", Inferred, false},
		{"empty", "", Inferred, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs, _, err := Build([]Candidate{candidate("px:92", "must", tt.quote, 0)}, jobText, catalogue(t))
			if err != nil {
				t.Fatal(err)
			}
			if reqs[0].Origin != tt.origin || (reqs[0].Quote != "") != tt.kept {
				t.Errorf("origin=%s quote=%q", reqs[0].Origin, reqs[0].Quote)
			}
		})
	}
}

func TestBuildResolvesSkills(t *testing.T) {
	c := func(id, name string) Candidate {
		x := candidate(id, "must", "", 0)
		x.Name = name
		return x
	}
	reqs, notes, err := Build([]Candidate{
		c("px:999999", "postgres"), // unknown id, known alias
		c("", "Apache Kafka"),      // not in the graph
		c("px:999999", ""),         // nothing usable
	}, jobText, catalogue(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 2 || reqs[0].Skill != "px:14" || reqs[1].Skill != "x:apache-kafka" {
		t.Errorf("reqs = %+v", reqs)
	}
	if len(notes) != 1 {
		t.Errorf("notes = %q, want one for the skipped item", notes)
	}
}

// An id naming one catalogue skill and a name naming another is not guessed at
// (audit finding L-01, skill references); a name the catalogue does not know
// leaves the id in charge.
func TestBuildSkipsAnIdAndNameThatDisagree(t *testing.T) {
	c := func(id, name string) Candidate {
		x := candidate(id, "must", "", 0)
		x.Name = name
		return x
	}
	reqs, notes, err := Build([]Candidate{
		c("px:92", "Python"),      // SQL's id, Python's name
		c("px:14", "postgres"),    // the same skill by an alias
		c("px:52", "Golang (Go)"), // a name the catalogue does not know
	}, jobText, catalogue(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 2 || reqs[0].Skill != "px:14" || reqs[1].Skill != "px:52" {
		t.Errorf("reqs = %+v", reqs)
	}
	if len(notes) != 1 || notes[0] != "Skipped item 1: its skill id and name disagree." {
		t.Errorf("notes = %q", notes)
	}
}

func TestBuildRejectsContractBreaches(t *testing.T) {
	bad := []func(*Candidate){
		func(c *Candidate) { c.Concept = 4 },
		func(c *Candidate) { c.Practice = -1 },
		func(c *Candidate) { c.Importance = "mandatory" },
		func(c *Candidate) { c.Origin = "manual" }, // a model may not claim this
		func(c *Candidate) { c.AltGroup = -1 },
		func(c *Candidate) { c.AltGroup = MaxAltGroup + 1 },
	}
	for i, mutate := range bad {
		c := candidate("px:92", "must", "", 0)
		mutate(&c)
		reqs, _, err := Build([]Candidate{candidate("px:75", "must", "", 0), c}, jobText, catalogue(t))
		if !errors.Is(err, ErrInvalidCandidate) || reqs != nil {
			t.Errorf("case %d: reqs=%v err=%v, want everything rejected", i, reqs, err)
		}
	}
}

func TestBuildMergesDuplicatesAndLoneGroups(t *testing.T) {
	reqs, _, err := Build([]Candidate{
		candidate("px:92", "nice", "", 0),
		candidate("px:92", "must", "You need strong SQL.", 0),
		candidate("px:75", "must", "", 0),
		candidate("px:75", "not_required", "", 0),
		candidate("px:56", "must", "", 7), // a group with one member
	}, jobText, catalogue(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 3 {
		t.Fatalf("len = %d, want 3", len(reqs))
	}
	if reqs[0].Importance != Must || reqs[0].Quote == "" {
		t.Errorf("SQL = %+v", reqs[0])
	}
	if reqs[1].Importance != Unconfirmed {
		t.Errorf("contradictory Python = %s, want unconfirmed", reqs[1].Importance)
	}
	if reqs[2].AltGroup != 0 {
		t.Errorf("lone group = %d, want 0", reqs[2].AltGroup)
	}
}

func TestBuildLimit(t *testing.T) {
	var many []Candidate
	for i := range MaxRequirements + 3 {
		c := candidate("", "must", "", 0)
		c.Name = fmt.Sprintf("Tool %d", i)
		many = append(many, c)
	}
	reqs, notes, err := Build(many, jobText, catalogue(t))
	if err != nil || len(reqs) != MaxRequirements || len(notes) != 1 {
		t.Errorf("len=%d notes=%d err=%v", len(reqs), len(notes), err)
	}
}
