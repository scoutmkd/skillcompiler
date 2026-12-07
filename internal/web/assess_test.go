package web

import (
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/llm"
)

var (
	assessLink  = regexp.MustCompile(`href="(/goals/\d+/assess\?step=[^"]+)"`)
	hiddenNonce = regexp.MustCompile(`name="nonce" value="([0-9a-f]+)"`)
)

// form builds the posted fields for a probe set, with the first right questions
// answered correctly.
func form(t *testing.T, page, setID string, right int) url.Values {
	t.Helper()
	set, ok := assess.Default().Set(setID)
	if !ok {
		t.Fatalf("no probe set %s", setID)
	}
	nonce := hiddenNonce.FindStringSubmatch(page)
	if nonce == nil {
		t.Fatalf("no nonce on the page: %s", page)
	}
	step := regexp.MustCompile(`name="step" value="([^"]+)"`).FindStringSubmatch(page)
	if step == nil {
		t.Fatalf("no step on the page: %s", page)
	}
	version := versionOf.FindStringSubmatch(page)
	if version == nil || version[1] != strconv.Itoa(set.Version) {
		t.Fatalf("the form does not name set version %d: %s", set.Version, page)
	}
	v := url.Values{"set": {setID}, "nonce": {nonce[1]}, "step": {step[1]}, "version": {version[1]}}
	for i, q := range set.Questions {
		answer := q.Correct
		if i >= right {
			for _, o := range q.Options {
				if o.ID != q.Correct {
					answer = o.ID
					break
				}
			}
		}
		v.Set("q_"+q.ID, answer)
	}
	return v
}

// pathWithChecks builds a path whose first check is SQL concept at level 2, for
// a developer who claims SQL but has nothing assessed.
func pathWithChecks(t *testing.T, base string) (profile, goalPath, page string) {
	t.Helper()
	profile = newProfile(t, base)
	post(t, base+"/profiles/"+profile+"/skills", url.Values{"skill": {"SQL"}, "concept": {"3"}, "practice": {"3"}})
	goalPath = confirmedGoal(t, base, profile)
	_, page, _ = post(t, base+goalPath+"/path", nil)
	return profile, goalPath, page
}

func TestTakeAnAssessmentFromTheCheckAndSeeThePathChange(t *testing.T) {
	db := filepath.Join(t.TempDir(), "app.db")
	base, stop := start(t, db, llm.FaultNone)
	profile, goalPath, page := pathWithChecks(t, base)

	links := assessLink.FindAllStringSubmatch(page, -1)
	if len(links) < 2 || !strings.Contains(page, "You reported level 3. Nothing has checked it yet.") {
		t.Fatalf("the checks must offer an assessment: %d links", len(links))
	}

	// The question page never contains the key or the explanations.
	status, qpage := get(t, base+links[0][1])
	if status != 200 {
		t.Fatalf("assessment page: %d", status)
	}
	setID := regexp.MustCompile(`name="set" value="([^"]+)"`).FindStringSubmatch(qpage)[1]
	set, _ := assess.Default().Set(setID)
	for _, want := range []string{"What this check can and cannot show", "Submit answers", set.Questions[0].Prompt, `type="radio"`, "fieldset"} {
		if !strings.Contains(qpage, want) {
			t.Errorf("assessment page lacks %q", want)
		}
	}
	for _, q := range set.Questions {
		if strings.Contains(qpage, q.Why) {
			t.Errorf("the explanation of %s is shown before submission", q.ID)
		}
	}
	if strings.Contains(qpage, "The answer is") || strings.Contains(qpage, "Correct answer") {
		t.Error("the page reveals the answers before submission")
	}

	// An incomplete submission is refused, nothing is recorded, and the chosen answer is kept.
	partial := form(t, qpage, setID, 3)
	partial.Del("q_q3")
	status, body, _ := post(t, base+goalPath+"/assess", partial)
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "Answer every question") ||
		!regexp.MustCompile(`value="`+partial.Get("q_q1")+`" checked`).MatchString(body) {
		t.Errorf("incomplete submission: %d", status)
	}
	if _, profilePage := get(t, base+"/profiles/"+profile); !strings.Contains(profilePage, "No assessments yet") {
		t.Error("an incomplete submission was recorded")
	}

	// A complete one records the attempt and shows the result.
	full := form(t, qpage, setID, 3)
	status, result, path := post(t, base+goalPath+"/assess", full)
	if status != 200 || !strings.Contains(path, goalPath+"/assessments/") {
		t.Fatalf("submit: %d at %s", status, path)
	}
	for _, want := range []string{
		"3 of 3 correct", "Passed", "counted as evidence", "What this shows", "What remains uncertain",
		"not by AI", "Before", "Self-reported, not assessed", "Supported by assessment",
		"A passed check now supports", "Estimated preparation, learning and checks", "learning plus the checks still to take", "Earlier evidence", "Review your answers",
		set.Questions[0].Why, "Open your learning path",
	} {
		if !strings.Contains(result, want) {
			t.Errorf("result page lacks %q", want)
		}
	}
	if strings.Contains(strings.ToLower(result), "guarantee") {
		t.Error("the result must not promise anything")
	}

	// Posting the same form again (back button, double click) returns the same result.
	status, again, path2 := post(t, base+goalPath+"/assess", full)
	if status != 200 || path2 != path || !strings.Contains(again, "3 of 3 correct") {
		t.Errorf("duplicate submission: %d at %s", status, path2)
	}
	_, profilePage := get(t, base+"/profiles/"+profile)
	if n := strings.Count(profilePage, "/assessments/"); n != 1 {
		t.Errorf("%d attempts for one submission", n)
	}

	// The checked requirement is gone from the path, and the history explains why.
	_, page = get(t, base+goalPath+"/path")
	if links2 := assessLink.FindAllStringSubmatch(page, -1); len(links2) != len(links)-1 {
		t.Errorf("checks: %d before, %d after one pass", len(links), len(links2))
	}

	// Everything survives a restart, including the history.
	stop()
	base, _ = start(t, db, llm.FaultNone)
	if status, body := get(t, base+path); status != 200 || !strings.Contains(body, "3 of 3 correct") {
		t.Errorf("result after restart: %d", status)
	}
	if _, profilePage := get(t, base+"/profiles/"+profile); !strings.Contains(profilePage, "Assessment history") || !strings.Contains(profilePage, "Passed") {
		t.Error("history lost after restart")
	}
}

func TestFailedAssessmentAddsLearningAndShowsTheHistory(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	_, goalPath, page := pathWithChecks(t, base)
	_, qpage := get(t, base+assessLink.FindStringSubmatch(page)[1])
	setID := regexp.MustCompile(`name="set" value="([^"]+)"`).FindStringSubmatch(qpage)[1]

	_, result, _ := post(t, base+goalPath+"/assess", form(t, qpage, setID, 0))
	for _, want := range []string{"0 of 3 correct", "Not passed", "Gap shown by a check", "Added", "Complete that learning first", "Earlier evidence"} {
		if !strings.Contains(result, want) {
			t.Errorf("failed result lacks %q", want)
		}
	}
	if strings.Contains(result, "Check again") {
		t.Error("another set was offered for a check that became learning (M7 review R3)")
	}
	// The failure sits beside the claim: both stay in the evidence log.
	_, page = get(t, base+goalPath+"/path")
	if !strings.Contains(page, "Learn") {
		t.Error("a failed check should add a learning step")
	}
}

func TestUnsupportedCheckSaysSoInsteadOfPretending(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	profile := newProfile(t, base)
	post(t, base+"/profiles/"+profile+"/skills", url.Values{"skill": {"Pandas"}, "concept": {"0"}, "practice": {"2"}})
	_, body, goalPath := post(t, base+"/goals", goal(profile, "Fictional role. We need Pandas for reporting."))
	judge(t, base, body, "Pandas", url.Values{"importance": {"must"}, "concept": {"0"}, "practice": {"2"}})
	post(t, base+goalPath+"/confirm", nil)
	_, page, _ := post(t, base+goalPath+"/path", nil)

	if !strings.Contains(page, "No assessment is available yet") || strings.Contains(page, "Take assessment") {
		t.Fatalf("an unsupported check must say so and offer nothing: %s", page)
	}
	step := regexp.MustCompile(`assess\?step=([^"]+)"`).FindStringSubmatch(page)
	if step == nil {
		t.Fatal("no explanation link")
	}
	_, why := get(t, base+goalPath+"/assess?step="+step[1])
	for _, want := range []string{"no curated assessment", "not verified", "No assessment is available for this check"} {
		if !strings.Contains(why, want) {
			t.Errorf("explanation lacks %q", want)
		}
	}
	if strings.Contains(why, `type="radio"`) {
		t.Error("no questions may be offered")
	}
}

func TestAssessmentRejectsBadRequests(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	_, goalPath, page := pathWithChecks(t, base)
	_, qpage := get(t, base+assessLink.FindStringSubmatch(page)[1])
	setID := regexp.MustCompile(`name="set" value="([^"]+)"`).FindStringSubmatch(qpage)[1]

	if status, _ := get(t, base+goalPath+"/assess?step=learn:px:92:practice"); status != http.StatusUnprocessableEntity {
		t.Errorf("a step that is not a check: %d", status)
	}
	if status, _ := get(t, base+goalPath+"/assess"); status != http.StatusUnprocessableEntity {
		t.Errorf("no step: %d", status)
	}
	if status, _ := get(t, base+"/goals/999/assessments/1"); status != http.StatusNotFound {
		t.Errorf("unknown result: %d", status)
	}
	bad := form(t, qpage, setID, 3)
	bad.Set("q_q1", "z")
	if status, _, _ := post(t, base+goalPath+"/assess", bad); status != http.StatusUnprocessableEntity {
		t.Errorf("an option that does not exist: %d", status)
	}
	bad = form(t, qpage, setID, 3)
	bad.Set("set", "python-practice-2-a")
	if status, _, _ := post(t, base+goalPath+"/assess", bad); status != http.StatusUnprocessableEntity {
		t.Errorf("a set about a skill this opportunity does not ask for: %d", status)
	}
	bad = form(t, qpage, setID, 3)
	bad.Set("nonce", "short")
	if status, _, _ := post(t, base+goalPath+"/assess", bad); status != http.StatusUnprocessableEntity {
		t.Errorf("a forged nonce: %d", status)
	}
	// A cross-site post is refused before anything is read.
	req, _ := http.NewRequest(http.MethodPost, base+goalPath+"/assess", strings.NewReader(form(t, qpage, setID, 3).Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := http.DefaultClient.Do(req)
	if status, _, _ := read(t, res, err); status != http.StatusForbidden {
		t.Errorf("cross-site: %d", status)
	}
}
