package web

import (
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/llm"
)

const pathJob = `Fictional data platform role. You need strong SQL and PostgreSQL.
Python is not required. Docker is a nice to have.
You will write services in Java or Go.`

var (
	stepForm = regexp.MustCompile(`name="step_id" value="([^"]+)"`)
	seqField = regexp.MustCompile(`name="seq" value="(\d+)"`)
)

// confirmedGoal creates a goal for the profile, decides every requirement and
// confirms them. It returns the goal's path, e.g. /goals/1.
func confirmedGoal(t *testing.T, base, profile string) string {
	t.Helper()
	_, body, goalPath := post(t, base+"/goals", goal(profile, pathJob))
	body = judge(t, base, body, "SQL", must("2"))
	body = judge(t, base, body, "PostgreSQL", must("2"))
	body = judge(t, base, body, "Python", url.Values{"importance": {"not_required"}, "concept": {"0"}, "practice": {"0"}})
	body = judge(t, base, body, "Docker", url.Values{"importance": {"nice"}, "concept": {"0"}, "practice": {"1"}})
	body = judge(t, base, body, "Java", url.Values{"importance": {"must"}, "concept": {"0"}, "practice": {"2"}, "alt_group": {"1"}})
	judge(t, base, body, "Golang", url.Values{"importance": {"must"}, "concept": {"0"}, "practice": {"2"}, "alt_group": {"1"}})
	if status, _, _ := post(t, base+goalPath+"/confirm", nil); status != 200 {
		t.Fatalf("confirm: %d", status)
	}
	return goalPath
}

func TestPathFromProfileToProgress(t *testing.T) {
	db := filepath.Join(t.TempDir(), "app.db")
	base, stop := start(t, db, llm.FaultNone)
	profile := newProfile(t, base)
	// The developer claims SQL but nothing has checked it.
	post(t, base+"/profiles/"+profile+"/skills", url.Values{"skill": {"SQL"}, "concept": {"3"}, "practice": {"3"}})
	goalPath := confirmedGoal(t, base, profile)

	// Before compiling there is no path.
	_, page := get(t, base+goalPath+"/path")
	if !strings.Contains(page, "Compile my learning path") {
		t.Fatalf("no compile button: %s", page)
	}
	status, page, path := post(t, base+goalPath+"/path", nil)
	if status != 200 || path != goalPath+"/path" {
		t.Fatalf("compile: %d at %s", status, path)
	}

	for _, want := range []string{
		"Your choice is needed",
		"You reported level 3. Nothing has checked it yet.",
		"PostgreSQL",
		"Docker",
		"(estimate)",
		"Do this next",
		"Take assessment",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("path page lacks %q", want)
		}
	}
	if strings.Contains(page, "Python") {
		t.Error("Python is not required and must not be on the path")
	}
	// Choosing a route adds only that route's steps, after a recalculation.
	post(t, base+goalPath+"/routes", url.Values{"group": {"1"}, "skill_id": {"px:52"}})
	_, page = get(t, base+goalPath+"/path")
	if !strings.Contains(page, "Your inputs changed") || !strings.Contains(page, "Golang") || strings.Contains(page, "<h3>1. Java") {
		t.Errorf("stale banner or preview missing: %s", page)
	}
	_, page, _ = post(t, base+goalPath+"/path", nil)
	if strings.Contains(page, "Your choice is needed") || !strings.Contains(page, "Golang") {
		t.Errorf("route not applied: %s", page)
	}
	if strings.Contains(page, "<h3>") && strings.Contains(page, "Java</h3>") {
		t.Error("the other alternative must not be on the path")
	}

	// Mark the first learning step complete: it moves to the ledger and is kept.
	first := stepForm.FindStringSubmatch(page)
	if first == nil {
		t.Fatalf("no step to complete: %s", page)
	}
	seq := seqField.FindStringSubmatch(page)
	if seq == nil {
		t.Fatalf("the completion form does not name its path version: %s", page)
	}
	// A form without the version it showed is refused, and records nothing.
	if status, _, _ := post(t, base+goalPath+"/path/complete", url.Values{"step_id": {first[1]}}); status != http.StatusUnprocessableEntity {
		t.Errorf("completion without a version: %d", status)
	}
	_, page, _ = post(t, base+goalPath+"/path/complete", url.Values{"step_id": {first[1]}, "seq": {seq[1]}})
	for _, want := range []string{"Completed work", "You marked", "What changed in version 3", "Kept"} {
		if !strings.Contains(page, want) {
			t.Errorf("after completing, page lacks %q", want)
		}
	}
	if strings.Contains(page, `value="`+first[1]+`"`) {
		t.Error("the completed step is still offered")
	}
	// Sending the same form again is refused: the path it showed is out of date.
	if status, _, _ := post(t, base+goalPath+"/path/complete", url.Values{"step_id": {first[1]}, "seq": {seq[1]}}); status != http.StatusUnprocessableEntity {
		t.Errorf("repeat completion: %d", status)
	}

	// Everything survives a restart.
	stop()
	base, _ = start(t, db, llm.FaultNone)
	_, page = get(t, base+goalPath+"/path")
	if !strings.Contains(page, "Completed work") || !strings.Contains(page, "version 3") || strings.Contains(page, "Your inputs changed") {
		t.Errorf("path state lost after restart: %s", page)
	}

	// Undoing keeps the audit trail and brings the step back.
	undo := regexp.MustCompile(`name="record_id" value="(\d+)"`).FindStringSubmatch(page)
	if undo == nil {
		t.Fatal("no undo form")
	}
	_, page, _ = post(t, base+goalPath+"/path/undo", url.Values{"record_id": {undo[1]}})
	if !strings.Contains(page, `value="`+first[1]+`"`) || !strings.Contains(page, "Nothing completed yet") {
		t.Errorf("undo did not restore the step: %s", page)
	}
	_, profilePage := get(t, base+"/profiles/"+profile)
	if !strings.Contains(profilePage, "retracted") || !strings.Contains(profilePage, "Learning completed") {
		t.Error("the retracted completion must stay visible in the evidence log")
	}
}

func TestProfileChangeMakesThePathStaleUntilRecalculated(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	profile := newProfile(t, base)
	goalPath := confirmedGoal(t, base, profile)
	post(t, base+goalPath+"/routes", url.Values{"group": {"1"}, "skill_id": {"px:52"}})
	post(t, base+goalPath+"/path", nil)

	_, page := get(t, base+goalPath+"/path")
	if strings.Contains(page, "Your inputs changed") {
		t.Fatal("a fresh path must not be stale")
	}
	// The developer now claims PostgreSQL practice 2 on the profile page.
	post(t, base+"/profiles/"+profile+"/skills", url.Values{"skill": {"PostgreSQL"}, "concept": {"0"}, "practice": {"2"}})
	_, page = get(t, base+goalPath+"/path")
	if !strings.Contains(page, "Your inputs changed") {
		t.Fatal("a profile change must be noticed")
	}
	_, page, _ = post(t, base+goalPath+"/path", nil)
	if !strings.Contains(page, "version 2") || strings.Contains(page, "Your inputs changed") || !strings.Contains(page, "Removed") {
		t.Errorf("recalculation not applied: %s", page)
	}
	// Recalculating with nothing new changes nothing.
	_, again, _ := post(t, base+goalPath+"/path", nil)
	if !strings.Contains(again, "version 2") || strings.Contains(again, "version 3") {
		t.Error("an unchanged path must not create a new version")
	}
}

// Audit finding G-02: a step whose prerequisite still needs learning is not
// offered as completable, and posting it anyway is refused.
func TestABlockedStepOffersNoCompletionForm(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	profile := newProfile(t, base)
	goalPath := confirmedGoal(t, base, profile)
	post(t, base+goalPath+"/routes", url.Values{"group": {"1"}, "skill_id": {"px:52"}})
	_, page, _ := post(t, base+goalPath+"/path", nil)

	const pg = "learn:px:14:practice" // PostgreSQL needs SQL first
	if strings.Contains(page, `name="step_id" value="`+pg+`"`) || !strings.Contains(page, "Marking complete opens once SQL at level") {
		t.Errorf("the blocked step is offered: %s", page)
	}
	if !strings.Contains(page, `name="step_id" value="learn:px:92:practice"`) || !strings.Contains(page, "learning only") {
		t.Errorf("the prerequisite must stay completable: %s", page)
	}
	seq := seqField.FindStringSubmatch(page)
	if seq == nil {
		t.Fatal("no path version on the page")
	}
	status, body, _ := post(t, base+goalPath+"/path/complete", url.Values{"step_id": {pg}, "seq": {seq[1]}})
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "still needs learning first") {
		t.Errorf("blocked completion: %d", status)
	}
}

func TestPathNeedsConfirmedRequirements(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	profile := newProfile(t, base)
	_, _, goalPath := post(t, base+"/goals", goal(profile, pathJob))

	_, page := get(t, base+goalPath+"/path")
	if !strings.Contains(page, "Confirm the requirements first") || strings.Contains(page, "Compile my learning path") {
		t.Errorf("unconfirmed goal: %s", page)
	}
	if status, _, _ := post(t, base+goalPath+"/path", nil); status != http.StatusUnprocessableEntity {
		t.Errorf("compiling before confirming: %d", status)
	}
	if status, _, _ := post(t, base+goalPath+"/path/complete", url.Values{"step_id": {"learn:px:92:practice"}}); status != http.StatusUnprocessableEntity {
		t.Errorf("completing before confirming: %d", status)
	}
}
