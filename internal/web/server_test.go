package web

import (
	"context"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/app"
	"github.com/scoutmkd/skillcompiler/internal/llm"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

const jobText = `Fictional role. You need strong SQL.
Python experience is not required.
We build services in Java or Go.`

// testToday is the date every test server believes it is, so deadline results
// do not depend on the day the tests run.
var testToday = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

// start runs the real server on the database at dbPath. The returned function
// stops it, so a test can restart on the same data.
func start(t *testing.T, dbPath string, fault llm.Fault) (base string, stop func()) {
	t.Helper()
	var live app.Extractor
	if fault != llm.FaultNone {
		// The real client with a faulty transport: nothing leaves the process.
		live = llm.New(llm.Config{APIKey: "unused", Transport: fault.Transport()})
	}
	return startWith(t, dbPath, live, fault)
}

// startWith runs the server with the given model client, which may be nil.
func startWith(t *testing.T, dbPath string, live app.Extractor, fault llm.Fault) (base string, stop func()) {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	st, err := store.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(app.New(st, tax, live, 10*time.Second, log), Mode{Live: live != nil, Model: "m", Fault: fault}, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	srv.now = func() time.Time { return testToday }
	handler, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(handler)
	stopped := false
	stop = func() {
		if !stopped {
			stopped = true
			ts.Close()
			_ = st.Close()
		}
	}
	t.Cleanup(stop)
	return ts.URL, stop
}

func read(t *testing.T, res *http.Response, err error) (int, string, string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, html.UnescapeString(string(body)), res.Request.URL.Path
}

func get(t *testing.T, u string) (int, string) {
	t.Helper()
	res, err := http.Get(u)
	status, body, _ := read(t, res, err)
	return status, body
}

// post submits a form and follows the redirect, as a browser would.
func post(t *testing.T, u string, form url.Values) (status int, body, path string) {
	t.Helper()
	res, err := http.PostForm(u, form)
	return read(t, res, err)
}

// newProfile creates a fictional profile through the form and returns its ID.
func newProfile(t *testing.T, base string) string {
	t.Helper()
	status, _, path := post(t, base+"/profiles", url.Values{
		"name": {"Ada Example"}, "headline": {"Fictional developer"}, "years": {"4"}, "weekly_hours": {"6"},
	})
	if status != 200 || !strings.HasPrefix(path, "/profiles/") {
		t.Fatalf("create profile: %d at %s", status, path)
	}
	return strings.TrimPrefix(path, "/profiles/")
}

func goal(profile, text string) url.Values {
	return url.Values{"profile": {profile}, "kind": {"job"}, "title": {"Fictional data role"}, "text": {text}}
}

// card returns the markup of one requirement.
func card(t *testing.T, body, name string) string {
	t.Helper()
	for _, part := range strings.Split(body, `<li class="card">`)[1:] {
		part, _, _ = strings.Cut(part, "</li>")
		if strings.Contains(part, "<h3>"+name+"</h3>") {
			return part
		}
	}
	return ""
}

func TestPasteReviewCorrectAndRestart(t *testing.T) {
	db := filepath.Join(t.TempDir(), "app.db")
	base, stop := start(t, db, llm.FaultNone)

	if status, body := get(t, base+"/"); status != 200 || !strings.Contains(body, "No API key: fallback mode") {
		t.Fatalf("home: %d %s", status, body)
	}

	profile := newProfile(t, base)
	status, body, path := post(t, base+"/goals", goal(profile, jobText))
	if status != 200 || !strings.HasPrefix(path, "/goals/") {
		t.Fatalf("create: %d at %s", status, path)
	}
	if !strings.Contains(body, "Fallback result, not AI") {
		t.Error("fallback results must be labelled")
	}
	python := card(t, body, "Python")
	for _, want := range []string{"Unconfirmed", "explicit", "Python experience is not required."} {
		if !strings.Contains(python, want) {
			t.Errorf("Python card lacks %q: %s", want, python)
		}
	}

	// Correct one requirement, remove one, add one.
	action := regexp.MustCompile(`action="(/goals/\d+/requirements/\d+)"`)
	_, body, _ = post(t, base+action.FindStringSubmatch(python)[1],
		url.Values{"importance": {"not_required"}, "concept": {"0"}, "practice": {"0"}})
	post(t, base+action.FindStringSubmatch(card(t, body, "Java"))[1]+"/remove", nil)
	post(t, base+path+"/requirements",
		url.Values{"skill": {"Apache Kafka"}, "importance": {"nice"}, "concept": {"1"}, "practice": {"2"}})

	stop()
	base, _ = start(t, db, llm.FaultNone)
	status, body = get(t, base+path)
	if status != 200 {
		t.Fatalf("after restart: %d", status)
	}
	if c := card(t, body, "Python"); !strings.Contains(c, "importance-not_required") || !strings.Contains(c, "reviewed by you") {
		t.Errorf("correction lost: %s", c)
	}
	if card(t, body, "Java") != "" {
		t.Error("removed requirement came back")
	}
	if c := card(t, body, "Apache Kafka"); !strings.Contains(c, "manual") || !strings.Contains(c, "Nice to have") {
		t.Errorf("added requirement lost: %s", c)
	}
}

func TestEveryFaultIsVisibleAndKeepsTheText(t *testing.T) {
	wantNote := map[llm.Fault]error{
		llm.FaultTimeout:   llm.ErrTimeout,
		llm.FaultRateLimit: llm.ErrRateLimited,
		llm.FaultServer:    llm.ErrUnavailable,
		llm.FaultInvalid:   llm.ErrInvalidResponse,
		llm.FaultRefusal:   llm.ErrRefused,
	}
	for fault, cause := range wantNote {
		t.Run(string(fault), func(t *testing.T) {
			t.Parallel() // the simulated timeout takes two seconds
			base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), fault)
			status, body, _ := post(t, base+"/goals", goal(newProfile(t, base), jobText))
			if status != 200 {
				t.Fatalf("status %d", status)
			}
			for _, want := range []string{
				"Fault injection: " + string(fault),
				"The live analysis failed: " + cause.Error(),
				"We build services in Java or Go.",
				"Try live analysis",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("page lacks %q", want)
				}
			}
		})
	}
}

func TestRejectsBadRequests(t *testing.T) {
	base, _ := start(t, filepath.Join(t.TempDir(), "app.db"), llm.FaultNone)
	profile := newProfile(t, base)

	t.Run("invalid input keeps what was typed", func(t *testing.T) {
		form := goal(profile, "kept description")
		form.Set("title", "   ")
		status, body, _ := post(t, base+"/goals", form)
		if status != http.StatusUnprocessableEntity || !strings.Contains(body, "kept description") {
			t.Errorf("status %d", status)
		}
	})
	t.Run("cross-site post", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodPost, base+"/goals", strings.NewReader(goal(profile, "x").Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		res, err := http.DefaultClient.Do(req)
		if status, _, _ := read(t, res, err); status != http.StatusForbidden {
			t.Errorf("status %d, want 403", status)
		}
	})
	t.Run("oversized body", func(t *testing.T) {
		status, _, _ := post(t, base+"/goals", goal(profile, strings.Repeat("x", maxBodyBytes)))
		if status != http.StatusRequestEntityTooLarge {
			t.Errorf("status %d, want 413", status)
		}
	})
	t.Run("unknown pages", func(t *testing.T) {
		for _, p := range []string{"/goals/999", "/goals/abc", "/nothing", "/templates/layout.html"} {
			if status, _ := get(t, base+p); status != http.StatusNotFound {
				t.Errorf("%s: status %d, want 404", p, status)
			}
		}
	})
	t.Run("imported markup is escaped", func(t *testing.T) {
		form := goal(profile, "<script>alert(1)</script> SQL")
		res, err := http.PostForm(base+"/goals", form)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "<script>") {
			t.Error("unescaped markup in page")
		}
		if res.Header.Get("Content-Security-Policy") == "" {
			t.Error("missing security header")
		}
	})
	t.Run("stylesheet", func(t *testing.T) {
		if status, body := get(t, base+"/static/style.css"); status != 200 || !strings.Contains(body, "--accent") {
			t.Errorf("status %d", status)
		}
	})
}
