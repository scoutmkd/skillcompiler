package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// fixture is a stand-in model for tests. Nothing it returns is real model output.
type fixture struct {
	reply  llm.Extraction
	err    error
	wait   bool   // block until the context ends
	onCall func() // runs when the model is called
}

func (f *fixture) ExtractRequirements(ctx context.Context, _ learning.GoalKind, _ string, _ []taxonomy.Skill) (llm.Extraction, error) {
	if f.onCall != nil {
		f.onCall()
	}
	if f.wait {
		<-ctx.Done()
		return llm.Extraction{}, llm.ErrTimeout
	}
	return f.reply, f.err
}

func (f *fixture) Model() string { return "fixture" }

func oneSQL() llm.Extraction {
	return llm.Extraction{Candidates: []learning.Candidate{{
		SkillID: "px:92", Concept: 2, Practice: 2, Importance: "must", Origin: "explicit", Quote: "strong SQL",
	}}}
}

func newService(t *testing.T, live Extractor) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	return New(st, tax, live, time.Second, slog.New(slog.DiscardHandler)), st
}

// profileFor creates a fictional profile and returns its ID.
func profileFor(t *testing.T, s *Service) int64 {
	t.Helper()
	id, err := s.CreateProfile(context.Background(), ProfileInput{Name: "Fictional developer", Years: 3, WeeklyHours: 5})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func create(t *testing.T, s *Service, text string) GoalView {
	t.Helper()
	id, err := s.CreateGoal(context.Background(), profileFor(t, s), learning.KindProject, "Fictional project", text)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Goal(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func outcomes(t *testing.T, st *store.Store) []string {
	t.Helper()
	calls, err := st.Calls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range calls {
		out = append(out, c.Outcome)
	}
	return out
}

const text = "You need strong SQL. Python experience is not required. We use Java or Go."

func TestWithoutAKeyEverythingIsUnconfirmed(t *testing.T) {
	s, st := newService(t, nil)
	v := create(t, s, text)

	if v.Goal.Source != learning.SourceFallback || !strings.Contains(v.Goal.Note, "No API key") {
		t.Errorf("goal = %+v", v.Goal)
	}
	got := map[string]string{}
	for _, r := range v.Requirements {
		if r.Importance != learning.Unconfirmed {
			t.Errorf("%s = %s; keyword matching must not judge importance", r.Name, r.Importance)
		}
		got[r.Name] = r.Quote
	}
	// The quote lets the user see the negation the matcher cannot read.
	if got["Python"] != "Python experience is not required." {
		t.Errorf("Python quote = %q", got["Python"])
	}
	for _, name := range []string{"SQL", "Java", "Golang"} {
		if got[name] == "" {
			t.Errorf("missing %s in %v", name, got)
		}
	}
	if len(outcomes(t, st)) != 0 {
		t.Error("no call must be recorded without a model")
	}
}

func TestLiveResult(t *testing.T) {
	s, st := newService(t, &fixture{reply: oneSQL()})
	v := create(t, s, text)
	if v.Goal.Source != learning.SourceLive || len(v.Requirements) != 1 || v.Requirements[0].Importance != learning.Must {
		t.Errorf("view = %+v", v)
	}
	if got := outcomes(t, st); !slices.Equal(got, []string{"ok"}) {
		t.Errorf("outcomes = %v", got)
	}
}

func TestFailuresFallBackAndKeepTheText(t *testing.T) {
	invalid := oneSQL()
	invalid.Candidates[0].Concept = 9

	tests := []struct {
		name    string
		live    *fixture
		outcome string
	}{
		{"rate limit", &fixture{err: llm.ErrRateLimited}, "rate_limited"},
		{"refusal", &fixture{err: llm.ErrRefused}, "refused"},
		{"deadline", &fixture{wait: true}, "timeout"},
		{"contract breach", &fixture{reply: invalid}, "invalid_response"},
		{"unknown error", &fixture{err: errors.New("secret detail")}, "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, st := newService(t, tt.live)
			s.timeout = 20 * time.Millisecond
			v := create(t, s, text)

			if v.Goal.Source != learning.SourceFallback || v.Goal.Text != text {
				t.Errorf("goal = %+v", v.Goal)
			}
			if !strings.Contains(v.Goal.Note, "failed") || strings.Contains(v.Goal.Note, "secret") {
				t.Errorf("note = %q", v.Goal.Note)
			}
			if len(v.Requirements) == 0 {
				t.Error("expected keyword matches")
			}
			if got := outcomes(t, st); !slices.Equal(got, []string{tt.outcome}) {
				t.Errorf("outcomes = %v, want %s", got, tt.outcome)
			}
		})
	}
}

func TestFailedRetryKeepsLiveResults(t *testing.T) {
	model := &fixture{reply: oneSQL()}
	s, _ := newService(t, model)
	id := create(t, s, text).Goal.ID

	model.err = llm.ErrUnavailable
	if err := s.Extract(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	v, err := s.Goal(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if v.Goal.Source != learning.SourceLive || len(v.Requirements) != 1 || !strings.Contains(v.Goal.Note, "unchanged") {
		t.Errorf("view = %+v", v)
	}
}

func TestResultIsSavedWhenTheRequestIsCancelled(t *testing.T) {
	s, _ := newService(t, nil)
	id := create(t, s, text).Goal.ID

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The user leaves the page while the call is in flight.
	s.live = &fixture{onCall: cancel, err: context.Canceled}
	if err := s.Extract(ctx, id); err != nil {
		t.Fatalf("Extract: %v", err)
	}
	v, err := s.Goal(context.Background(), id)
	if err != nil || !strings.Contains(v.Goal.Note, "cancelled") {
		t.Errorf("note = %q, err = %v", v.Goal.Note, err)
	}
}

func TestInputValidation(t *testing.T) {
	s, _ := newService(t, nil)
	long := strings.Repeat("é", MaxTextRunes+1)
	cases := []struct {
		kind        learning.GoalKind
		title, text string
	}{
		{"other", "t", "x"},
		{learning.KindJob, "  ", "x"},
		{learning.KindJob, "t", ""},
		{learning.KindJob, "t", long},
		{learning.KindJob, strings.Repeat("t", MaxTitleRunes+1), "x"},
	}
	for i, c := range cases {
		var inputErr *InputError
		if _, err := s.CreateGoal(context.Background(), profileFor(t, s), c.kind, c.title, c.text); !errors.As(err, &inputErr) {
			t.Errorf("case %d: err = %v", i, err)
		}
	}
	goals, err := s.Goals(context.Background())
	if err != nil || len(goals) != 0 {
		t.Errorf("rejected input must not be saved: %v %v", goals, err)
	}
}

func TestUserCorrections(t *testing.T) {
	ctx := context.Background()
	s, _ := newService(t, nil)
	id := create(t, s, "We use SQL.").Goal.ID
	judged := Judgement{Concept: 2, Practice: 3, Importance: learning.Must}

	if err := s.AddRequirement(ctx, id, "  Apache   Kafka ", judged); err != nil {
		t.Fatal(err)
	}
	if err := s.AddRequirement(ctx, id, "postgres", judged); err != nil {
		t.Fatal(err)
	}
	v, err := s.Goal(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range v.Requirements {
		names = append(names, r.Name)
	}
	if want := []string{"Apache Kafka", "PostgreSQL", "SQL"}; !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}

	var inputErr *InputError
	if err := s.UpdateRequirement(ctx, id, v.Requirements[0].ID, Judgement{Importance: "x"}); !errors.As(err, &inputErr) {
		t.Errorf("invalid judgement err = %v", err)
	}
	if err := s.AddRequirement(ctx, 99, "SQL", judged); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown goal err = %v", err)
	}
}

func TestSentence(t *testing.T) {
	long := strings.Repeat("word ", 60) + "SQL " + strings.Repeat("more ", 60)
	tests := []struct{ text, term, want string }{
		{"We use Node.js daily. Other.", "Node.js", "We use Node.js daily."},
		{"First line\nneeds SQL\nlast", "SQL", "needs SQL"},
		{"Do you know SQL? Good.", "SQL", "Do you know SQL?"},
	}
	for _, tt := range tests {
		i := strings.Index(tt.text, tt.term)
		if got := sentence(tt.text, i, i+len(tt.term)); got != tt.want {
			t.Errorf("sentence(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
	i := strings.Index(long, "SQL")
	if got := sentence(long, i, i+3); !strings.Contains(got, "SQL") || len(got) > 2*quoteContext+3 || !strings.Contains(long, got) {
		t.Errorf("long sentence = %q (%d bytes)", got, len(got))
	}
}
