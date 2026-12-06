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

var requirementAction = regexp.MustCompile(`action="(/goals/\d+/requirements/\d+)"`)

// judge sets the importance and levels of one requirement through its form.
func judge(t *testing.T, base, body, name string, form url.Values) string {
	t.Helper()
	c := card(t, body, name)
	m := requirementAction.FindStringSubmatch(c)
	if m == nil {
		t.Fatalf("no form for %s in %s", name, c)
	}
	status, body, _ := post(t, base+m[1], form)
	if status != 200 {
		t.Fatalf("judge %s: status %d", name, status)
	}
	return body
}

func must(level string) url.Values {
	return url.Values{"importance": {"must"}, "concept": {level}, "practice": {level}}
}

func TestProfileCreateEditClaimAndRestart(t *testing.T) {
	db := filepath.Join(t.TempDir(), "app.db")
	base, stop := start(t, db, llm.FaultNone)

	if status, body, _ := post(t, base+"/profiles", url.Values{"name": {" "}, "years": {"3"}, "weekly_hours": {"5"}}); status != http.StatusUnprocessableEntity ||
		!strings.Contains(body, "Give a profile name") {
		t.Fatalf("blank name: %d", status)
	}
	if status, _, _ := post(t, base+"/profiles", url.Values{"name": {"Ada"}, "years": {"many"}, "weekly_hours": {"5"}}); status != http.StatusUnprocessableEntity {
		t.Errorf("unreadable years: %d", status)
	}

	id := newProfile(t, base)
	profile := base + "/profiles/" + id
	status, body, _ := post(t, profile, url.Values{
		"name": {"Ada L."}, "headline": {"Data engineer"}, "experience": {"Fictional pipelines"}, "years": {"7"}, "weekly_hours": {"9"},
	})
	if status != 200 || !strings.Contains(body, "Ada L.") || !strings.Contains(body, "7 years of experience") || !strings.Contains(body, "540 minutes a week") {
		t.Fatalf("edit: %d %s", status, body)
	}
	post(t, profile+"/skills", url.Values{"skill": {"PostgreSQL"}, "concept": {"3"}, "practice": {"1"}})
	_, body, _ = post(t, profile+"/skills", url.Values{"skill": {"Apache Kafka"}, "concept": {"1"}, "practice": {"0"}})
	for _, want := range []string{"PostgreSQL", "Apache Kafka", "proficient (3)", "Self-report"} {
		if !strings.Contains(body, want) {
			t.Errorf("profile page lacks %q", want)
		}
	}

	stop()
	base, _ = start(t, db, llm.FaultNone)
	_, body = get(t, base+"/profiles/"+id)
	for _, want := range []string{"Ada L.", "Data engineer", "Fictional pipelines", "PostgreSQL", "Apache Kafka"} {
		if !strings.Contains(body, want) {
			t.Errorf("after restart the profile page lacks %q", want)
		}
	}

	// Withdrawing a claim keeps the log.
	_, body, _ = post(t, base+"/profiles/"+id+"/skills/clear", url.Values{"skill_id": {"x:apache-kafka"}})
	if !strings.Contains(body, "records are never edited") && !strings.Contains(body, "Records are never edited") {
		t.Error("the evidence log is missing")
	}
}

func TestRequirementReviewConfirmAndGaps(t *testing.T) {
	db := filepath.Join(t.TempDir(), "app.db")
	base, stop := start(t, db, llm.FaultNone)
	profile := newProfile(t, base)
	post(t, base+"/profiles/"+profile+"/skills", url.Values{"skill": {"SQL"}, "concept": {"3"}, "practice": {"3"}})

	_, body, goalPath := post(t, base+"/goals", goal(profile, jobText))

	// Nothing is analysed before confirmation.
	if _, gaps := get(t, base+goalPath+"/gaps"); !strings.Contains(gaps, "Confirm the requirements first") {
		t.Errorf("gaps before confirming: %s", gaps)
	}
	// Unconfirmed proposals block confirmation.
	status, errPage, _ := post(t, base+goalPath+"/confirm", nil)
	if status != http.StatusUnprocessableEntity || !strings.Contains(errPage, "still unconfirmed") {
		t.Fatalf("confirm with unconfirmed items: %d", status)
	}

	// Decide every item: SQL required, Python excluded, Java or Go as alternatives.
	body = judge(t, base, body, "SQL", must("2"))
	body = judge(t, base, body, "Python", url.Values{"importance": {"not_required"}, "concept": {"0"}, "practice": {"0"}})
	body = judge(t, base, body, "Java", url.Values{"importance": {"must"}, "concept": {"2"}, "practice": {"2"}, "alt_group": {"1"}})
	body = judge(t, base, body, "Golang", url.Values{"importance": {"must"}, "concept": {"2"}, "practice": {"2"}, "alt_group": {"1"}})
	if !strings.Contains(body, "alternative group 1") {
		t.Error("the alternative group is not shown on the requirement")
	}
	if strings.Contains(body, "Needs your decision") {
		t.Error("no item should still need a decision")
	}

	status, gaps, path := post(t, base+goalPath+"/confirm", nil)
	if status != 200 || path != goalPath+"/gaps" {
		t.Fatalf("confirm: %d at %s", status, path)
	}
	for _, want := range []string{
		"Self-reported, not assessed", // SQL: claimed, never assessed
		"Claimed: proficient (3)",
		"Assessment-supported: none",
		"Group 1: Golang or Java",
		"choose a route", // equal effort: nothing chosen for the developer
		"Marked not required",
		"estimate",
	} {
		if !strings.Contains(strings.ToLower(gaps), strings.ToLower(want)) {
			t.Errorf("gaps page lacks %q", want)
		}
	}
	if strings.Contains(gaps, "%") {
		t.Error("the page must not show a readiness percentage")
	}

	// Choose a route; it survives a restart.
	_, gaps, _ = post(t, base+goalPath+"/routes", url.Values{"group": {"1"}, "skill_id": {"px:52"}})
	if !strings.Contains(gaps, "You chose Golang") {
		t.Errorf("route not shown: %s", gaps)
	}
	stop()
	base, _ = start(t, db, llm.FaultNone)
	if _, gaps = get(t, base+goalPath+"/gaps"); !strings.Contains(gaps, "You chose Golang") {
		t.Error("route lost after restart")
	}

	// A later edit makes the confirmation out of date.
	_, body, _ = post(t, base+goalPath+"/requirements", url.Values{"skill": {"Docker"}, "importance": {"nice"}, "concept": {"1"}, "practice": {"1"}})
	if !strings.Contains(body, "changed the requirements after confirming") {
		t.Error("edit after confirmation not flagged")
	}
	if _, gaps = get(t, base+goalPath+"/gaps"); !strings.Contains(gaps, "confirm again") {
		t.Error("gaps must say the confirmation is out of date")
	}
}

func TestOneProfileNeverSeesAnothersEvidence(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	ada, grace := newProfile(t, base), newProfile(t, base)
	post(t, base+"/profiles/"+ada+"/skills", url.Values{"skill": {"SQL"}, "concept": {"3"}, "practice": {"3"}})

	_, body, path := post(t, base+"/goals", goal(grace, "You need SQL."))
	judge(t, base, body, "SQL", must("2"))
	_, gaps, _ := post(t, base+path+"/confirm", nil)
	if !strings.Contains(gaps, "Claimed: none") || strings.Contains(gaps, "Claimed: proficient") {
		t.Errorf("Grace's goal used Ada's claim: %s", gaps)
	}
	if _, page := get(t, base+"/profiles/"+grace); !strings.Contains(page, "No skills yet") {
		t.Error("Grace's profile shows Ada's skills")
	}
}

func TestHostHeaderValidation(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	port := base[strings.LastIndex(base, ":"):]

	tests := []struct {
		host string
		want int
	}{
		{"127.0.0.1" + port, http.StatusOK},
		{"localhost" + port, http.StatusOK},
		{"LOCALHOST" + port, http.StatusOK},
		{"[::1]" + port, http.StatusOK},
		{"localhost", http.StatusOK},
		{"evil.example", http.StatusForbidden},
		{"evil.example" + port, http.StatusForbidden},
		{"localhost.evil.example" + port, http.StatusForbidden},
		{"192.168.1.20" + port, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			for _, p := range []string{"/", "/static/style.css"} {
				req, err := http.NewRequest(http.MethodGet, base+p, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Host = tt.host
				res, err := http.DefaultClient.Do(req)
				if status, _, _ := read(t, res, err); status != tt.want {
					t.Errorf("Host %q on %s: status %d, want %d", tt.host, p, status, tt.want)
				}
			}
		})
	}
}

func TestExtraAllowedHost(t *testing.T) {
	s := &Server{allowed: map[string]bool{"workstation.lan": true}}
	h := s.hostGuard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for host, want := range map[string]int{"workstation.lan:8080": http.StatusNoContent, "localhost:8080": http.StatusForbidden} {
		rec := &statusRecorder{}
		req, _ := http.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		h.ServeHTTP(rec, req)
		if rec.code != want {
			t.Errorf("Host %s: %d, want %d", host, rec.code, want)
		}
	}
}

type statusRecorder struct {
	code   int
	header http.Header
}

func (r *statusRecorder) Header() http.Header {
	if r.header == nil {
		r.header = http.Header{}
	}
	return r.header
}
func (r *statusRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (r *statusRecorder) WriteHeader(code int)        { r.code = code }
