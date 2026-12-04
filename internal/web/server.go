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
	"net/http"
	"slices"
	"strconv"

	"github.com/scoutmkd/skillcompiler/internal/app"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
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
	svc   *app.Service
	mode  Mode
	log   *slog.Logger
	pages map[string]*template.Template
}

var importanceLabels = map[learning.Importance]string{
	learning.Must:        "Required",
	learning.Nice:        "Nice to have",
	learning.NotRequired: "Not required",
	learning.Unconfirmed: "Unconfirmed",
}

// New parses the templates. A broken template fails here, at startup.
func New(svc *app.Service, mode Mode, log *slog.Logger) (*Server, error) {
	funcs := template.FuncMap{
		"importanceLabel": func(i learning.Importance) string { return importanceLabels[i] },
		"importances": func() []learning.Importance {
			return []learning.Importance{learning.Must, learning.Nice, learning.NotRequired, learning.Unconfirmed}
		},
		"levels": func() []learning.Level {
			return []learning.Level{learning.LevelNone, learning.LevelAware, learning.LevelWorking, learning.LevelProficient}
		},
	}
	s := &Server{svc: svc, mode: mode, log: log, pages: map[string]*template.Template{}}
	for _, name := range []string{"home", "goal", "error"} {
		t, err := template.New("layout.html").Funcs(funcs).
			ParseFS(files, "templates/layout.html", "templates/"+name+".html")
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
	mux.HandleFunc("POST /goals", s.createGoal)
	mux.HandleFunc("GET /goals/{id}", s.showGoal)
	mux.HandleFunc("POST /goals/{id}/extract", s.extract)
	mux.HandleFunc("POST /goals/{id}/requirements", s.addRequirement)
	mux.HandleFunc("POST /goals/{id}/requirements/{rid}", s.updateRequirement)
	mux.HandleFunc("POST /goals/{id}/requirements/{rid}/remove", s.removeRequirement)

	// Rejects cross-site form posts using the browser's own fetch metadata.
	protected := http.NewCrossOriginProtection().Handler(mux)
	return securityHeaders(http.MaxBytesHandler(protected, maxBodyBytes)), nil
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

	// Home page.
	Goals []learning.Goal
	Form  goalForm

	// Goal page.
	View   app.GoalView
	Skills []taxonomy.Skill
}

type goalForm struct {
	Kind  learning.GoalKind
	Title string
	Text  string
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
	status, message := http.StatusInternalServerError, "Something went wrong. Your saved work is unaffected."
	switch {
	case errors.Is(err, store.ErrNotFound):
		status, message = http.StatusNotFound, "That page does not exist."
	case errors.As(err, &tooLarge):
		status, message = http.StatusRequestEntityTooLarge, "That is too much text to submit."
	case errors.As(err, &inputErr):
		status, message = http.StatusUnprocessableEntity, inputErr.Message
	default:
		s.log.Error("request failed", "error", err)
	}
	s.render(w, status, "error", page{Title: "Problem", Error: message})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	s.renderHome(w, r, http.StatusOK, goalForm{Kind: learning.KindJob}, "")
}

func (s *Server) renderHome(w http.ResponseWriter, r *http.Request, status int, form goalForm, message string) {
	goals, err := s.svc.Goals(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, status, "home", page{Title: "Your goals", Goals: goals, Form: form, Error: message})
}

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
	id, err := s.svc.CreateGoal(r.Context(), form.Kind, form.Title, form.Text)
	var inputErr *app.InputError
	switch {
	case errors.As(err, &inputErr):
		// Show the form again with what they typed.
		s.renderHome(w, r, http.StatusUnprocessableEntity, form, inputErr.Message)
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
	s.render(w, http.StatusOK, "goal", page{Title: view.Goal.Title, View: view, Skills: skills})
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
	return app.Judgement{
		Concept:    level("concept"),
		Practice:   level("practice"),
		Importance: learning.Importance(r.PostForm.Get("importance")),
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
