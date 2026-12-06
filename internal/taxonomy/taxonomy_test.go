package taxonomy

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler"
)

func loadReal(t *testing.T) *Taxonomy {
	t.Helper()
	tax, err := Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return tax
}

func TestLoadSuppliedGraph(t *testing.T) {
	tax := loadReal(t)

	var supplied, custom int
	for _, s := range tax.Skills() {
		if s.Custom {
			custom++
		} else {
			supplied++
		}
	}
	if supplied != 100 {
		t.Errorf("supplied skills = %d, want 100", supplied)
	}
	if custom == 0 {
		t.Error("expected overlay skills")
	}
	fastAPI, ok := tax.Resolve("fastapi")
	if !ok || fastAPI.Parent != "px:75" {
		t.Errorf("Resolve(fastapi) = %+v, %v", fastAPI, ok)
	}
}

func TestMentions(t *testing.T) {
	tax := loadReal(t)

	tests := []struct {
		name, text string
		want       []string
	}{
		{"whole words only", "We use JavaScript daily.", []string{"JavaScript"}},
		{"longest name wins", "Design a REST API.", []string{"Design", "REST API"}},
		{"punctuated names", "C#, C++, .NET Core and Node.js.", []string{"C#", "C++", ".NET Core", "Node.js"}},
		{"aliases", "Postgres and k8s, plus Airflow", []string{"PostgreSQL", "Kubernetes", "Apache Airflow"}},
		{"Go the language", "Services written in Go.", []string{"Golang"}},
		{"go the verb", "You will go far.", nil},
		{"inside another word", "NoSQLish PythonicStyle", nil},
		{"non-ASCII neighbours", "naïve éPython Python…", []string{"Python"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, m := range tax.Mentions(tt.text) {
				got = append(got, m.Skill.Name)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Mentions(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestLoadRejectsBadOverlay(t *testing.T) {
	graph := []byte(`[{"id":1,"name":"A","parent_id":null},{"id":2,"name":"B","parent_id":null}]`)

	tests := []struct {
		name, overlay, wantErr string
	}{
		{"unknown field", `{"version":1,"prereqs":[]}`, "unknown field"},
		{"unknown skill", `{"version":1,"aliases":[{"skill":"px:9","names":["n"]}]}`, "unknown skill"},
		{"ambiguous alias", `{"version":1,"aliases":[{"skill":"px:1","names":["B"]}]}`, "used by both"},
		{"cycle", `{"version":1,"prerequisites":[
			{"skill":"px:1","requires":"px:2","level":1,"why":""},
			{"skill":"px:2","requires":"px:1","level":1,"why":""}]}`, "cycle"},
		{"self", `{"version":1,"prerequisites":[{"skill":"px:1","requires":"px:1","level":1,"why":""}]}`, "cycle"},
		{"level", `{"version":1,"prerequisites":[{"skill":"px:1","requires":"px:2","level":4,"why":""}]}`, "out of range"},
		{"transfer unknown skill", `{"version":1,"transfers":[{"from":"px:1","to":"px:9","aspect":"concept","max_level":1,"why":""}]}`, "unknown skill"},
		{"transfer to itself", `{"version":1,"transfers":[{"from":"px:1","to":"px:1","aspect":"concept","max_level":1,"why":""}]}`, "to itself"},
		{"transfer aspect", `{"version":1,"transfers":[{"from":"px:1","to":"px:2","aspect":"both","max_level":1,"why":""}]}`, "unknown aspect"},
		{"transfer level", `{"version":1,"transfers":[{"from":"px:1","to":"px:2","aspect":"practice","max_level":0,"why":""}]}`, "out of range"},
		{"effort unknown skill", `{"version":1,"effort":[{"skill":"px:9","percent":100}]}`, "unknown skill"},
		{"effort twice", `{"version":1,"effort":[{"skill":"px:1","percent":100},{"skill":"px:1","percent":120}]}`, "twice"},
		{"activity unknown skill", `{"version":1,"activities":[{"skill":"px:9","aspect":"practice","level":1,"activity":"a","outcome":"b","demonstrate":"c"}]}`, "unknown skill"},
		{"activity aspect", `{"version":1,"activities":[{"skill":"px:1","aspect":"x","level":1,"activity":"a","outcome":"b","demonstrate":"c"}]}`, "unknown aspect"},
		{"activity level", `{"version":1,"activities":[{"skill":"px:1","aspect":"practice","level":0,"activity":"a","outcome":"b","demonstrate":"c"}]}`, "out of range"},
		{"activity text", `{"version":1,"activities":[{"skill":"px:1","aspect":"practice","level":1,"activity":"a","outcome":"","demonstrate":"c"}]}`, "required"},
		{"activity link", `{"version":1,"activities":[{"skill":"px:1","aspect":"practice","level":1,"activity":"see https://example.org","outcome":"b","demonstrate":"c"}]}`, "links are not allowed"},
		{"activity twice", `{"version":1,"activities":[
			{"skill":"px:1","aspect":"practice","level":1,"activity":"a","outcome":"b","demonstrate":"c"},
			{"skill":"px:1","aspect":"practice","level":1,"activity":"a","outcome":"b","demonstrate":"c"}]}`, "twice"},
		{"effort range", `{"version":1,"effort":[{"skill":"px:1","percent":500}]}`, "outside 50 to 300"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(graph, []byte(tt.overlay))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			if tt.wantErr == "cycle" && !errors.Is(err, ErrCycle) {
				t.Errorf("err = %v, want ErrCycle", err)
			}
		})
	}
}

func TestCustomSkill(t *testing.T) {
	s, ok := CustomSkill("Apache  Kafka!")
	if !ok || s.ID != "x:apache-kafka" || !s.Custom {
		t.Errorf("CustomSkill = %+v, %v", s, ok)
	}
	if _, ok := CustomSkill("  --  "); ok {
		t.Error("a name without letters or digits must be rejected")
	}
}

func TestTransfersAndEffort(t *testing.T) {
	tax := loadReal(t)

	got := tax.Transfers("px:52") // Go
	if len(got) == 0 {
		t.Fatal("expected transfers into Go")
	}
	for _, tr := range got {
		if tr.To != "px:52" || tr.From == tr.To {
			t.Errorf("transfer %+v is not into Go", tr)
		}
	}
	if !slices.IsSortedFunc(got, func(a, b Transfer) int { return strings.Compare(string(a.From)+a.Aspect, string(b.From)+b.Aspect) }) {
		t.Error("transfers must come in a fixed order")
	}
	if tax.EffortPercent("px:88") != 150 || tax.EffortPercent("px:75") != 100 {
		t.Errorf("effort = %d, %d", tax.EffortPercent("px:88"), tax.EffortPercent("px:75"))
	}
}

func TestCuratedActivitiesAndPrerequisites(t *testing.T) {
	tax := loadReal(t)
	a, ok := tax.Activity("px:52", "practice", 2)
	if !ok || a.Activity == "" || a.Outcome == "" || a.Demonstrate == "" {
		t.Fatalf("Go practice 2 = %+v, %v", a, ok)
	}
	if _, ok := tax.Activity("px:52", "practice", 0); ok {
		t.Error("level 0 has no activity")
	}
	if got := tax.Prerequisites("px:430"); len(got) != 1 || got[0].Requires != "px:75" {
		t.Errorf("FastAPI prerequisites = %+v", got)
	}
	// Hierarchy is not a prerequisite: PostgreSQL's parent SQL is listed only because
	// the overlay says so, and Next.js's parent Node.js is not.
	for _, p := range tax.Prerequisites("px:113") {
		if p.Requires == "px:33" {
			t.Error("a parent link must not become a prerequisite")
		}
	}
}
