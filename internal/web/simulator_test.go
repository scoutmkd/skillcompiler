package web

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/llm"
)

func TestSimulatorShowsFictionalProfilesWithoutAModelOrAccount(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/s.db", llm.FaultNone)
	status, body := get(t, base+"/simulator")
	if status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	for _, want := range []string{
		"Fictional demonstration", "Avery Example", "Blake Example", "Casey Example", "Devon Example",
		"Hypothesis to test", "no platform endorses it", "not scores, rankings or recommendations",
		"Fits estimated learning budget", "May fit", "synthetic", "Related knowledge",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if !slices.IsSorted([]int{strings.Index(body, "Avery"), strings.Index(body, "Blake"), strings.Index(body, "Casey"), strings.Index(body, "Devon")}) {
		t.Error("profiles are not in alphabetical order")
	}
	lower := strings.ToLower(body)
	for _, banned := range []string{"verified ready", "guarantee", "best candidate", "top candidate", "rank 1", "recommended hire", "match score"} {
		if strings.Contains(lower, banned) {
			t.Errorf("page contains %q", banned)
		}
	}
	if regexp.MustCompile(`\d+\s*%\s*(ready|match|fit|suitab)`).MatchString(lower) {
		t.Error("page shows a percentage readiness or match")
	}
	for _, link := range []string{`href="/"`, `href="/simulator"`} {
		if !strings.Contains(body, link) {
			t.Errorf("no navigation link %s", link)
		}
	}
	// The developer side links to it and back.
	if _, home := get(t, base+"/"); !strings.Contains(home, `href="/simulator"`) {
		t.Error("the developer workspace does not link to the simulator")
	}
}

func TestSimulatorSensitivityShowsBeforeAndAfterAndResets(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/s.db", llm.FaultNone)
	_, plain := get(t, base+"/simulator")
	if strings.Contains(plain, "simulated") && strings.Contains(plain, "If the changed requirements applied") {
		t.Error("the plain page already shows a simulation")
	}
	link := regexp.MustCompile(`href="(/simulator\?relax=[^"]+)"`).FindStringSubmatch(plain)
	if link == nil {
		t.Fatal("no what-if link")
	}
	status, changed := get(t, base+link[1])
	if status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	for _, want := range []string{"If the changed requirements applied (hypothetical)", "hypothetically desirable", "Reset to the original brief", "Restore as mandatory", "The brief itself is unchanged"} {
		if !strings.Contains(changed, want) {
			t.Errorf("changed page lacks %q", want)
		}
	}
	if strings.Count(changed, "If the changed requirements applied") != 4 {
		t.Error("not every developer was recomputed")
	}
	_, reset := get(t, base+"/simulator")
	if reset != plain {
		t.Error("the page after a reset differs from the original")
	}
}

// M8D: with Docker hypothetically desirable, its requirement chip holds three
// tags. On a 320 or 390 pixel screen it overflowed the page, because the chip
// could not wrap its own contents. Layout is measured in a browser (the M8D
// mobile check); this keeps the rule that fixed it and the chips it applies to,
// in both states.
func TestSimulatorRequirementChipsCanWrap(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/s.db", llm.FaultNone)
	_, plain := get(t, base+"/simulator")
	link := regexp.MustCompile(`href="(/simulator\?relax=[^"]+)"`).FindStringSubmatch(plain)
	if link == nil {
		t.Fatal("no what-if link")
	}
	_, changed := get(t, base+link[1])
	for name, page := range map[string]string{"as written": plain, "hypothetical": changed} {
		if strings.Count(page, `class="reqchip`) < 4 || !strings.Contains(page, "/static/style.css") {
			t.Errorf("%s: requirement chips or stylesheet missing", name)
		}
	}
	if !strings.Contains(changed, `class="reqchip relaxed"`) {
		t.Error("the hypothetical page does not mark the relaxed requirement")
	}
	_, css := get(t, base+"/static/style.css")
	rule := regexp.MustCompile(`(?m)^\.reqchip \{([^}]*)\}`).FindStringSubmatch(css)
	if rule == nil || !strings.Contains(rule[1], "flex-wrap: wrap") || !strings.Contains(rule[1], "max-width: 100%") {
		t.Errorf("a requirement chip can no longer wrap: %v", rule)
	}
}

func TestSimulatorRefusesUnknownChangesAndEscapes(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/s.db", llm.FaultNone)
	for _, bad := range []string{"req:px:14", "<script>alert(1)</script>", "group:1"} {
		res, err := http.Get(base + "/simulator?relax=" + url.QueryEscape(bad))
		status, body, _ := read(t, res, err)
		if status != http.StatusUnprocessableEntity || strings.Contains(body, "<script>alert(1)</script>") {
			t.Errorf("%q: status %d", bad, status)
		}
		if !strings.Contains(body, "cannot be changed") || strings.Contains(body, "If the changed requirements applied") {
			t.Errorf("%q: the page should show the original brief with a message", bad)
		}
	}
}

func TestSimulatorIsIsolatedFromRealProfilesAndStoresNothing(t *testing.T) {
	db := t.TempDir() + "/s.db"
	base, stop := start(t, db, llm.FaultNone)
	profile, goalPath, _ := pathWithChecks(t, base)
	_, before := get(t, base+goalPath+"/path")
	_, profilePage := get(t, base+"/profiles/"+profile)

	_, body := get(t, base+"/simulator?relax=req%3Apx%3A52")
	if strings.Contains(body, "Ada Example") || strings.Contains(body, "Fictional data role") {
		t.Error("a real profile or goal appeared in the simulator")
	}
	stop()

	// Everything the developer saved is exactly as it was, after a restart.
	base, _ = start(t, db, llm.FaultNone)
	if _, after := get(t, base+goalPath+"/path"); after != before {
		t.Error("the path changed")
	}
	if _, after := get(t, base+"/profiles/"+profile); after != profilePage {
		t.Error("the profile changed")
	}
}
