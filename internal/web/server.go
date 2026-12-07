// Package web serves the HTML interface.
package web

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/app"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
	"github.com/scoutmkd/skillcompiler/internal/simulate"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

//go:embed templates static
var files embed.FS

// Large enough for the longest goal text after form encoding.
const maxBodyBytes = 256 << 10

// Mode describes how the model is configured, so every page can say so.
type Mode struct {
	Live  bool
	Model string
	Fault llm.Fault
}

// Server renders pages and handles forms.
type Server struct {
	svc     *app.Service
	mode    Mode
	log     *slog.Logger
	pages   map[string]*template.Template
	allowed map[string]bool  // host names this server answers to
	now     func() time.Time // today's date for deadline planning; replaced in tests
}

// loopbackHosts are always accepted: the application is meant for the local machine.
var loopbackHosts = []string{"localhost", "127.0.0.1", "::1"}

var importanceLabels = map[learning.Importance]string{
	learning.Must:        "Required",
	learning.Nice:        "Nice to have",
	learning.NotRequired: "Not required",
	learning.Unconfirmed: "Unconfirmed",
}

// New parses the templates. A broken template fails here, at startup.
// extraHosts lists host names, besides the loopback ones, that may be used in
// the address bar; requests with any other Host header are refused.
func New(svc *app.Service, mode Mode, extraHosts []string, log *slog.Logger) (*Server, error) {
	s := &Server{svc: svc, mode: mode, log: log, pages: map[string]*template.Template{}, allowed: map[string]bool{}, now: time.Now}
	for _, h := range slices.Concat(loopbackHosts, extraHosts) {
		s.allowed[strings.ToLower(strings.Trim(h, "[]"))] = true
	}
	for _, name := range []string{"home", "goal", "gaps", "path", "assess", "result", "deadline", "simulator", "profile", "profile_form", "error"} {
		t, err := template.New("layout.html").Funcs(templateFuncs()).
			ParseFS(files, "templates/layout.html", "templates/partials.html", "templates/"+name+".html")
		if err != nil {
			return nil, fmt.Errorf("parse %s page: %w", name, err)
		}
		s.pages[name] = t
	}
	return s, nil
}

// Handler returns the routes wrapped in the security middleware.
func (s *Server) Handler() (http.Handler, error) {
	static, err := fs.Sub(files, "static")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux() // patterns with methods and {wildcards}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /profiles/new", s.newProfile)
	mux.HandleFunc("POST /profiles", s.createProfile)
	mux.HandleFunc("GET /profiles/{id}", s.showProfile)
	mux.HandleFunc("GET /profiles/{id}/edit", s.editProfile)
	mux.HandleFunc("POST /profiles/{id}", s.updateProfile)
	mux.HandleFunc("POST /profiles/{id}/skills", s.setClaim)
	mux.HandleFunc("POST /profiles/{id}/skills/clear", s.clearClaim)
	mux.HandleFunc("POST /goals", s.createGoal)
	mux.HandleFunc("GET /goals/{id}", s.showGoal)
	mux.HandleFunc("POST /goals/{id}/confirm", s.confirm)
	mux.HandleFunc("GET /goals/{id}/gaps", s.showGaps)
	mux.HandleFunc("POST /goals/{id}/routes", s.chooseRoute)
	mux.HandleFunc("GET /goals/{id}/path", s.showPath)
	mux.HandleFunc("POST /goals/{id}/path", s.recalculate)
	mux.HandleFunc("POST /goals/{id}/path/complete", s.completeStep)
	mux.HandleFunc("POST /goals/{id}/path/undo", s.undoCompletion)
	mux.HandleFunc("GET /simulator", s.showSimulator)
	mux.HandleFunc("GET /goals/{id}/deadline", s.showDeadline)
	mux.HandleFunc("POST /goals/{id}/deadline", s.setDeadline)
	mux.HandleFunc("GET /goals/{id}/assess", s.showAssessment)
	mux.HandleFunc("POST /goals/{id}/assess", s.submitAssessment)
	mux.HandleFunc("GET /goals/{id}/assessments/{attempt}", s.showResult)
	mux.HandleFunc("POST /goals/{id}/extract", s.extract)
	mux.HandleFunc("POST /goals/{id}/requirements", s.addRequirement)
	mux.HandleFunc("POST /goals/{id}/requirements/{rid}", s.updateRequirement)
	mux.HandleFunc("POST /goals/{id}/requirements/{rid}/remove", s.removeRequirement)

	// Rejects cross-site form posts using the browser's own fetch metadata.
	protected := http.NewCrossOriginProtection().Handler(mux)
	return s.hostGuard(securityHeaders(http.MaxBytesHandler(protected, maxBodyBytes))), nil
}

// hostGuard refuses requests whose Host header is not one of ours. A page on an
// attacker's domain that is re-pointed at 127.0.0.1 (DNS rebinding) still sends
// the attacker's name, so it never reaches the application.
func (s *Server) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !s.allowed[strings.Trim(host, "[]")] {
			http.Error(w, "This address is not allowed. Use http://localhost or http://127.0.0.1.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// page is the data every template receives.
type page struct {
	Title string
	Mode  Mode
	Error string
	Nav   string // the workflow step shown as current
	// InlineError: the page shows Error itself, next to the form it is about.
	InlineError bool
	Flow        flow

	// Home page.
	Profiles []learning.Profile
	Goals    []app.GoalRow

	// Profile pages.
	Profile     app.ProfileView
	ProfileForm profileForm
	Form        goalForm
	SkillForm   skillForm

	// Goal pages.
	View   app.GoalView
	Skills []taxonomy.Skill
	Gaps   app.GapView
	Path   app.PathView

	// Deadline page.
	Deadline app.DeadlineView

	// Client simulator page.
	Sim simulate.Result

	// Assessment pages.
	Assess app.AssessmentView
	Result app.ResultView
}

// flow identifies the goal whose pages are shown, for the progress navigation.
// flow is the workspace context shown in the navigation: which profile and
// opportunity, and how far the opportunity has come.
type flow struct {
	GoalID      int64
	ProfileID   int64
	ProfileName string
	GoalTitle   string
	Confirmed   bool   // requirements confirmed and not edited since
	Undecided   bool   // requirements still need a decision or a new confirmation
	PathSeq     int    // latest saved path version, 0 when none
	Deadline    string // empty when none
	WeeklyMins  int
}

func (s *Server) flowFor(r *http.Request, g learning.Goal, p learning.Profile) flow {
	seq, err := s.svc.PathVersion(r.Context(), g.ID)
	if err != nil {
		s.log.Warn("path version for navigation", "goal", g.ID, "error", err)
	}
	return flow{
		GoalID: g.ID, ProfileID: p.ID, ProfileName: p.Name, GoalTitle: g.Title,
		Confirmed: g.Confirmed && !g.Edited(), Undecided: g.NeedsConfirmation(),
		PathSeq: seq, Deadline: g.Deadline, WeeklyMins: p.WeeklyMinutes,
	}
}

type goalForm struct {
	Kind  learning.GoalKind
	Title string
	Text  string
}

type profileForm struct {
	ID          int64
	Name        string
	Headline    string
	Experience  string
	Years       string
	WeeklyHours string
}

type skillForm struct {
	Skill    string
	Concept  int
	Practice int
}

// render builds the page in memory first, so a template error produces a clean
// 500 instead of half a page.
func (s *Server) render(w http.ResponseWriter, status int, name string, data page) {
	data.Mode = s.mode
	var buf bytes.Buffer
	if err := s.pages[name].ExecuteTemplate(&buf, "layout.html", data); err != nil {
		s.log.Error("render failed", "page", name, "error", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w) // the client has gone if this fails
}

// fail turns an error into a response without revealing internals.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	var inputErr *app.InputError
	var compileErr *app.CompileError
	status, message := http.StatusInternalServerError, "Something went wrong. Your saved work is unaffected."
	switch {
	case errors.Is(err, store.ErrNotFound):
		status, message = http.StatusNotFound, "That page does not exist."
	case errors.As(err, &tooLarge):
		status, message = http.StatusRequestEntityTooLarge, "That is too much text to submit."
	case errors.As(err, &inputErr):
		status, message = http.StatusUnprocessableEntity, inputErr.Message
	case errors.As(err, &compileErr):
		// The skill data itself is inconsistent, for example a prerequisite loop.
		s.log.Error("path could not be compiled", "error", err)
		status, message = http.StatusInternalServerError, "A learning path could not be built from the skill data. Your saved work is unaffected."
	default:
		s.log.Error("request failed", "error", err)
	}
	s.render(w, status, "error", page{Title: "Problem", Error: message})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.svc.Profiles(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	goals, err := s.svc.Goals(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "home", page{Title: "Home", Nav: "home", Profiles: profiles, Goals: goals})
}

// --- profiles ---

func (s *Server) newProfile(w http.ResponseWriter, _ *http.Request) {
	s.render(w, http.StatusOK, "profile_form", page{Title: "New profile", Nav: "profile", ProfileForm: profileForm{Years: "0", WeeklyHours: "5"}})
}

func (s *Server) editProfile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	v, err := s.svc.Profile(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	p := v.Profile
	s.render(w, http.StatusOK, "profile_form", page{Title: "Edit profile", Nav: "profile", ProfileForm: profileForm{
		ID: p.ID, Name: p.Name, Headline: p.Headline, Experience: p.Experience,
		Years: strconv.Itoa(p.Years), WeeklyHours: strconv.Itoa(p.WeeklyMinutes / 60),
	}})
}

func readProfileForm(r *http.Request) (profileForm, app.ProfileInput) {
	f := profileForm{
		Name: r.PostForm.Get("name"), Headline: r.PostForm.Get("headline"), Experience: r.PostForm.Get("experience"),
		Years: r.PostForm.Get("years"), WeeklyHours: r.PostForm.Get("weekly_hours"),
	}
	return f, app.ProfileInput{
		Name: f.Name, Headline: f.Headline, Experience: f.Experience,
		Years: atoi(f.Years), WeeklyHours: atoi(f.WeeklyHours),
	}
}

// atoi reads a whole number; anything else becomes -1, which validation rejects.
func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return -1
	}
	return n
}

func (s *Server) createProfile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	form, in := readProfileForm(r)
	id, err := s.svc.CreateProfile(r.Context(), in)
	s.afterProfileSave(w, r, form, id, err)
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = r.ParseForm()
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	form, in := readProfileForm(r)
	form.ID = id
	s.afterProfileSave(w, r, form, id, s.svc.UpdateProfile(r.Context(), id, in))
}

func (s *Server) afterProfileSave(w http.ResponseWriter, r *http.Request, form profileForm, id int64, err error) {
	var inputErr *app.InputError
	switch {
	case errors.As(err, &inputErr):
		s.render(w, http.StatusUnprocessableEntity, "profile_form", page{Title: "Profile", Nav: "profile", ProfileForm: form, Error: inputErr.Message, InlineError: true})
	case err != nil:
		s.fail(w, err)
	default:
		http.Redirect(w, r, "/profiles/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	}
}

func (s *Server) showProfile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderProfile(w, r, http.StatusOK, id, goalForm{Kind: learning.KindJob}, skillForm{Concept: 2, Practice: 2}, "")
}

func (s *Server) renderProfile(w http.ResponseWriter, r *http.Request, status int, id int64, form goalForm, skill skillForm, message string) {
	v, err := s.svc.Profile(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, status, "profile", page{
		Title: v.Profile.Name, Nav: "profile", Profile: v, Form: form, SkillForm: skill,
		Skills: s.svc.Skills(), Error: message,
	})
}

// profileAction runs a form action on a profile, then redirects back to it.
func (s *Server) profileAction(w http.ResponseWriter, r *http.Request, action func(id int64) error) {
	id, err := pathID(r, "id")
	if err == nil {
		err = r.ParseForm()
	}
	if err == nil {
		err = action(id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/profiles/"+strconv.FormatInt(id, 10)+"#skills", http.StatusSeeOther)
}

func (s *Server) setClaim(w http.ResponseWriter, r *http.Request) {
	s.profileAction(w, r, func(id int64) error {
		return s.svc.SetClaim(r.Context(), id, r.PostForm.Get("skill"),
			learning.Level(atoi(r.PostForm.Get("concept"))), learning.Level(atoi(r.PostForm.Get("practice"))))
	})
}

func (s *Server) clearClaim(w http.ResponseWriter, r *http.Request) {
	s.profileAction(w, r, func(id int64) error {
		return s.svc.ClearClaim(r.Context(), id, taxonomy.ID(r.PostForm.Get("skill_id")))
	})
}

// --- goals ---

func (s *Server) createGoal(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.fail(w, err)
		return
	}
	form := goalForm{
		Kind:  learning.GoalKind(r.PostForm.Get("kind")),
		Title: r.PostForm.Get("title"),
		Text:  r.PostForm.Get("text"),
	}
	profile, err := strconv.ParseInt(r.PostForm.Get("profile"), 10, 64)
	if err != nil {
		s.fail(w, store.ErrNotFound)
		return
	}
	id, err := s.svc.CreateGoal(r.Context(), profile, form.Kind, form.Title, form.Text)
	var inputErr *app.InputError
	switch {
	case errors.As(err, &inputErr):
		// Show the form again with what they typed.
		s.renderProfile(w, r, http.StatusUnprocessableEntity, profile, form, skillForm{Concept: 2, Practice: 2}, inputErr.Message)
	case err != nil:
		s.fail(w, err)
	default:
		redirectToGoal(w, r, id)
	}
}

func (s *Server) showGoal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	view, err := s.svc.Goal(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	// Offer only skills that are not listed yet.
	skills := slices.DeleteFunc(s.svc.Skills(), func(sk taxonomy.Skill) bool {
		return slices.ContainsFunc(view.Requirements, func(q store.Requirement) bool { return q.Skill == sk.ID })
	})
	s.render(w, http.StatusOK, "goal", page{
		Title: view.Goal.Title, Nav: "review", View: view, Skills: skills,
		Flow: s.flowFor(r, view.Goal, view.Profile),
	})
}

func (s *Server) showGaps(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	view, err := s.svc.Gaps(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "gaps", page{
		Title: "Skill gaps: " + view.Goal.Title, Nav: "gaps", Gaps: view,
		Flow: s.flowFor(r, view.Goal, view.Profile),
	})
}

// goalAction runs a form action on a goal, then redirects back to it
// (post, redirect, get), so reloading never repeats the action.
func (s *Server) goalAction(w http.ResponseWriter, r *http.Request, action func(goalID int64) error) {
	id, err := pathID(r, "id")
	if err == nil {
		err = r.ParseForm()
	}
	if err == nil {
		err = action(id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	redirectToGoal(w, r, id)
}

func (s *Server) extract(w http.ResponseWriter, r *http.Request) {
	s.goalAction(w, r, func(id int64) error { return s.svc.Extract(r.Context(), id) })
}

func (s *Server) showPath(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	view, err := s.svc.Path(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "path", page{
		Title: "Learning path: " + view.Goal.Title, Nav: "path", Path: view,
		Flow: s.flowFor(r, view.Goal, view.Profile),
	})
}

// pathAction runs an action on a goal's path, then redirects back to the path.
func (s *Server) pathAction(w http.ResponseWriter, r *http.Request, action func(goalID int64) error) {
	id, err := pathID(r, "id")
	if err == nil {
		err = r.ParseForm()
	}
	if err == nil {
		err = action(id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10)+"/path", http.StatusSeeOther)
}

func (s *Server) recalculate(w http.ResponseWriter, r *http.Request) {
	s.pathAction(w, r, func(id int64) error {
		_, err := s.svc.RecalculatePath(r.Context(), id)
		return err
	})
}

func (s *Server) completeStep(w http.ResponseWriter, r *http.Request) {
	s.pathAction(w, r, func(id int64) error {
		// The form names the path version it showed; one without it is refused.
		seq, _ := strconv.Atoi(r.PostForm.Get("seq"))
		return s.svc.CompleteStepAt(r.Context(), id, seq, r.PostForm.Get("step_id"))
	})
}

func (s *Server) undoCompletion(w http.ResponseWriter, r *http.Request) {
	s.pathAction(w, r, func(id int64) error {
		record, err := strconv.ParseInt(r.PostForm.Get("record_id"), 10, 64)
		if err != nil {
			return store.ErrNotFound
		}
		return s.svc.UndoCompletion(r.Context(), id, record)
	})
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = s.svc.ConfirmRequirements(r.Context(), id)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10)+"/gaps", http.StatusSeeOther)
}

func (s *Server) chooseRoute(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = r.ParseForm()
	}
	if err == nil {
		err = s.svc.ChooseRoute(r.Context(), id, atoi(r.PostForm.Get("group")), taxonomy.ID(r.PostForm.Get("skill_id")))
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10)+"/gaps", http.StatusSeeOther)
}

func (s *Server) addRequirement(w http.ResponseWriter, r *http.Request) {
	s.goalAction(w, r, func(id int64) error {
		return s.svc.AddRequirement(r.Context(), id, r.PostForm.Get("skill"), judgement(r))
	})
}

func (s *Server) updateRequirement(w http.ResponseWriter, r *http.Request) {
	s.goalAction(w, r, func(id int64) error {
		reqID, err := pathID(r, "rid")
		if err != nil {
			return err
		}
		return s.svc.UpdateRequirement(r.Context(), id, reqID, judgement(r))
	})
}

func (s *Server) removeRequirement(w http.ResponseWriter, r *http.Request) {
	s.goalAction(w, r, func(id int64) error {
		reqID, err := pathID(r, "rid")
		if err != nil {
			return err
		}
		return s.svc.RemoveRequirement(r.Context(), id, reqID)
	})
}

// judgement reads the level and importance fields. Unreadable values become
// invalid ones, which the service rejects.
func judgement(r *http.Request) app.Judgement {
	level := func(name string) learning.Level {
		n, err := strconv.Atoi(r.PostForm.Get(name))
		if err != nil {
			return -1
		}
		return learning.Level(n)
	}
	group := app.KeepGroup // a form without the field leaves the group alone
	if r.PostForm.Has("alt_group") {
		group = atoi(r.PostForm.Get("alt_group"))
	}
	return app.Judgement{
		Concept:    level("concept"),
		Practice:   level("practice"),
		Importance: learning.Importance(r.PostForm.Get("importance")),
		AltGroup:   group,
	}
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func redirectToGoal(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) showAssessment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	var view app.AssessmentView
	if retry := r.URL.Query().Get("retry"); retry != "" {
		var attempt int64
		if attempt, err = strconv.ParseInt(retry, 10, 64); err != nil {
			err = store.ErrNotFound
		} else {
			view, err = s.svc.RetryView(r.Context(), id, attempt)
		}
	} else {
		view, err = s.svc.Assessment(r.Context(), id, r.URL.Query().Get("step"), r.URL.Query().Get("set"))
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderAssessment(w, r, http.StatusOK, view, "")
}

func (s *Server) renderAssessment(w http.ResponseWriter, r *http.Request, status int, view app.AssessmentView, message string) {
	s.render(w, status, "assess", page{
		Title: "Check: " + view.Step.Name, Nav: "assess", Assess: view, Error: message,
		Flow: s.flowFor(r, view.Goal, view.Profile),
	})
}

// submitAssessment reads the answers (fields named q_<question>) and stores the
// attempt. An incomplete form is shown again with the answers already chosen.
func (s *Server) submitAssessment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		// Even the longest written answer is far below this.
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		err = r.ParseForm()
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if s.svc.IsWritten(r.PostForm.Get("set")) {
		s.submitWritten(w, r, id)
		return
	}
	answers := map[string]string{}
	for key, values := range r.PostForm {
		if question, ok := strings.CutPrefix(key, "q_"); ok {
			answers[question] = "multiple answers"
			if len(values) == 1 {
				answers[question] = values[0]
			}
		}
	}
	in := app.SubmitInput{
		StepID: r.PostForm.Get("step"), SetID: r.PostForm.Get("set"), Nonce: r.PostForm.Get("nonce"), Answers: answers,
		Version: formVersion(r),
	}
	attempt, err := s.svc.SubmitAssessment(r.Context(), id, in)
	if errors.Is(err, app.ErrIncomplete) {
		view, again := s.svc.Assessment(r.Context(), id, in.StepID, in.SetID)
		if again != nil {
			s.fail(w, again)
			return
		}
		view.Selected, view.Nonce = answers, in.Nonce
		s.renderAssessment(w, r, http.StatusUnprocessableEntity, view, err.Error())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10)+"/assessments/"+strconv.FormatInt(attempt.ID, 10), http.StatusSeeOther)
}

// formVersion is the assessment version an assessment form was shown with. A
// form that names none gets -1, which the service refuses for a new attempt;
// zero is reserved for in-process callers that show no form.
func formVersion(r *http.Request) int {
	v, err := strconv.Atoi(r.PostForm.Get("version"))
	if err != nil || v < 1 {
		return -1
	}
	return v
}

// submitWritten stores a written answer. A problem with the text itself shows the
// form again with the text kept; any other outcome, including an answer that
// could not be scored, is a result page, so nothing the learner typed is lost.
func (s *Server) submitWritten(w http.ResponseWriter, r *http.Request, id int64) {
	in := app.WrittenInput{
		StepID: r.PostForm.Get("step"), SetID: r.PostForm.Get("set"), Nonce: r.PostForm.Get("nonce"), Answer: r.PostForm.Get("answer"),
		Version: formVersion(r),
	}
	attempt, err := s.svc.SubmitWritten(r.Context(), id, in)
	var answerErr *app.AnswerError
	if errors.As(err, &answerErr) {
		view, again := s.svc.Assessment(r.Context(), id, in.StepID, in.SetID)
		if again != nil {
			s.fail(w, again)
			return
		}
		view.Draft, view.Nonce = in.Answer, in.Nonce
		s.renderAssessment(w, r, http.StatusUnprocessableEntity, view, answerErr.Message)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10)+"/assessments/"+strconv.FormatInt(attempt.ID, 10), http.StatusSeeOther)
}

func (s *Server) showResult(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	var attempt int64
	if err == nil {
		attempt, err = pathID(r, "attempt")
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	view, err := s.svc.Result(r.Context(), id, attempt)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "result", page{
		Title: "Assessment result: " + view.Attempt.Name, Nav: "assess", Result: view,
		Flow: s.flowFor(r, view.Goal, view.Profile),
	})
}

func (s *Server) showDeadline(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.fail(w, err)
		return
	}
	view, err := s.svc.Deadline(r.Context(), id, s.now())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderDeadline(w, r, http.StatusOK, view, "")
}

func (s *Server) renderDeadline(w http.ResponseWriter, r *http.Request, status int, view app.DeadlineView, message string) {
	s.render(w, status, "deadline", page{
		Title: "Deadline planning: " + view.Goal.Title, Nav: "deadline", Deadline: view, Error: message,
		Flow: s.flowFor(r, view.Goal, view.Profile),
	})
}

// setDeadline stores or clears the date (an empty field clears it).
func (s *Server) setDeadline(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err == nil {
		err = r.ParseForm()
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	var inputErr *app.InputError
	switch err = s.svc.SetDeadline(r.Context(), id, strings.TrimSpace(r.PostForm.Get("deadline")), s.now()); {
	case errors.As(err, &inputErr):
		view, again := s.svc.Deadline(r.Context(), id, s.now())
		if again != nil {
			s.fail(w, again)
			return
		}
		s.renderDeadline(w, r, http.StatusUnprocessableEntity, view, inputErr.Message)
	case err != nil:
		s.fail(w, err)
	default:
		http.Redirect(w, r, "/goals/"+strconv.FormatInt(id, 10)+"/deadline", http.StatusSeeOther)
	}
}

// showSimulator renders the fictional client scenario. The requirement changes
// travel in the address (relax=...), so nothing is stored and a page can be
// reloaded or shared exactly as it was.
func (s *Server) showSimulator(w http.ResponseWriter, r *http.Request) {
	res, err := s.svc.Simulate(r.URL.Query()["relax"])
	var inputErr *app.InputError
	if errors.As(err, &inputErr) {
		if res, err = s.svc.Simulate(nil); err == nil {
			s.render(w, http.StatusUnprocessableEntity, "simulator", page{Title: "Client simulator", Nav: "simulator", Sim: res, Error: inputErr.Message})
			return
		}
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "simulator", page{Title: "Client simulator", Nav: "simulator", Sim: res})
}
