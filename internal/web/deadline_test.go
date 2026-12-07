package web

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/app"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
)

func setDeadline(t *testing.T, base, goalPath, date string) (int, string) {
	t.Helper()
	return postRaw(t, base+goalPath+"/deadline", url.Values{"deadline": {date}})
}

func TestDeadlineFlowFromPathToProjectionAndBack(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/d.db", llm.FaultNone)
	_, goalPath, page := pathWithChecks(t, base)
	if !strings.Contains(page, goalPath+"/deadline") {
		t.Error("the path page does not link to deadline planning")
	}

	status, body := get(t, base+goalPath+"/deadline")
	if status != 200 || !strings.Contains(body, "No deadline is set") {
		t.Fatalf("before a deadline: %d", status)
	}

	// The checked-in Java or Golang choice is unresolved, so nothing is estimated.
	status, body, _ = post(t, base+goalPath+"/deadline", url.Values{"deadline": {"2026-12-27"}})
	if status != 200 {
		t.Fatalf("set: %d", status)
	}
	for _, want := range []string{"2026-12-27", "21 day(s)"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	for _, banned := range []string{"verified ready", "guaranteed", "% ready", "% prepared"} {
		if strings.Contains(strings.ToLower(body), banned) {
			t.Errorf("page promises %q", banned)
		}
	}

	status, body, _ = post(t, base+goalPath+"/deadline", url.Values{"deadline": {""}})
	if status != 200 || strings.Contains(body, "21 day(s)") {
		t.Errorf("clearing the deadline: %d", status)
	}
}

// Audit finding G-01a (M8D): a step that is mandatory from level 1 to 2 and
// desirable for the rest is shown as those parts, the desirable one as two
// ranges, on the deadline page.
func TestPartlyMandatoryStepShowsItsLevels(t *testing.T) {
	s, err := New(nil, Mode{}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	step := learning.Step{ID: "learn:px:1:concept", Kind: learning.StepLearn, Name: "Fictional skill", Aspect: learning.Concept,
		From: 0, Target: 3, Must: true, MustFrom: 1, MustTarget: 2, MustMinutes: 60, Minutes: 240}
	view := app.DeadlineView{Shown: true, Projection: learning.Project(learning.Inputs{
		Plan: learning.Plan{Steps: []learning.Step{step}}, Capacity: learning.Capacity{State: learning.Open, Minutes: 600, WeeklyMinutes: 300},
	})}
	rec := httptest.NewRecorder()
	s.render(rec, http.StatusOK, "deadline", page{Deadline: view})
	body := rec.Body.String()
	for _, want := range []string{"level 1 → 2)", "level 0 → 1 and level 2 → 3)"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestUnresolvedAlternativesAreNotEstimated(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/d.db", llm.FaultNone)
	_, goalPath, _ := pathWithChecks(t, base)
	_, body, _ := post(t, base+goalPath+"/deadline", url.Values{"deadline": {"2026-12-27"}})
	if !strings.Contains(body, "Cannot estimate until unresolved requirements are addressed") {
		t.Errorf("an unresolved alternative must not give a plan that looks complete:\n%s", body)
	}
}

func TestBadDeadlineIsRefusedAndKeepsTheOldOne(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/d.db", llm.FaultNone)
	_, goalPath, _ := pathWithChecks(t, base)
	post(t, base+goalPath+"/deadline", url.Values{"deadline": {"2026-12-27"}})
	for _, bad := range []string{"soon", "2026-02-30", "<script>alert(1)</script>"} {
		status, body := setDeadline(t, base, goalPath, bad)
		if status != http.StatusUnprocessableEntity {
			t.Errorf("%q: status %d", bad, status)
		}
		if strings.Contains(body, "<script>alert(1)</script>") {
			t.Error("input was echoed unescaped")
		}
	}
	if _, body := get(t, base+goalPath+"/deadline"); !strings.Contains(body, "2026-12-27") {
		t.Error("a refused date replaced the saved one")
	}
}

func TestExpiredAndSameDayDeadlinesSayNoTimeRemains(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/d.db", llm.FaultNone)
	_, goalPath, _ := pathWithChecks(t, base)
	for _, date := range []string{"2026-11-30", "2026-12-06"} {
		_, body, _ := post(t, base+goalPath+"/deadline", url.Values{"deadline": {date}})
		if strings.Contains(body, "Fits estimated learning budget") {
			t.Errorf("%s: no time remains but the page says the plan fits", date)
		}
		if !strings.Contains(strings.ToLower(body), "no learning time") && !strings.Contains(strings.ToLower(body), "passed") && !strings.Contains(strings.ToLower(body), "today") {
			t.Errorf("%s: the page does not say that no time remains", date)
		}
	}
}

func TestDeadlineNeedsAGoalAndWorksWithoutAModel(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/d.db", llm.FaultNone)
	if status, _ := get(t, base+"/goals/999/deadline"); status != http.StatusNotFound {
		t.Errorf("unknown goal: %d", status)
	}
	if status, _ := get(t, base+"/goals/abc/deadline"); status != http.StatusBadRequest && status != http.StatusNotFound {
		t.Errorf("bad id: %d", status)
	}
}

func TestUnblockerIsShownWhenMandatoryWorkDoesNotFitAndChangesNothing(t *testing.T) {
	base, _ := start(t, t.TempDir()+"/d.db", llm.FaultNone)
	profile := newProfile(t, base)
	_, body, goalPath := post(t, base+"/goals", goal(profile, pathJob))
	none := url.Values{"importance": {"not_required"}, "concept": {"0"}, "practice": {"0"}}
	body = judge(t, base, body, "SQL", must("2"))
	body = judge(t, base, body, "PostgreSQL", must("2"))
	for _, name := range []string{"Python", "Docker", "Java", "Golang"} {
		body = judge(t, base, body, name, none)
	}
	if status, _, _ := post(t, base+goalPath+"/confirm", nil); status != 200 {
		t.Fatalf("confirm: %d", status)
	}
	post(t, base+goalPath+"/path", nil)

	post(t, base+goalPath+"/deadline", url.Values{"deadline": {"2026-12-09"}})
	_, before := get(t, base+goalPath) // the navigation shows the deadline, so snapshot after setting it
	_, page := get(t, base+goalPath+"/deadline")
	for _, want := range []string{
		"Estimated preparation exceeds available capacity",
		"Deadline Unblocker", "More learning time per week", "A later deadline or project start", "A hypothetical requirement change",
		"simulated", "not recommendations to weaken", "Mandatory work the time does not reach",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if _, after := get(t, base+goalPath); after != before {
		t.Error("looking at the unblocker changed the saved requirements page")
	}
	for _, req := range []string{"SQL", "PostgreSQL"} {
		_, g := get(t, base+goalPath)
		if !strings.Contains(card(t, g, req), "must") && !strings.Contains(strings.ToLower(card(t, g, req)), "mandatory") {
			t.Errorf("%s no longer shows as mandatory", req)
		}
	}
}
