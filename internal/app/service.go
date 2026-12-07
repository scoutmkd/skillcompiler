// Package app holds the use cases: it saves input, asks the model when one is
// configured, validates the answer and falls back openly when that fails.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/llm"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Extractor is what this package needs from a model client. Go interfaces are
// satisfied implicitly, so it is declared here, by the consumer.
type Extractor interface {
	ExtractRequirements(ctx context.Context, kind learning.GoalKind, text string, skills []taxonomy.Skill) (llm.Extraction, error)
	Model() string
}

// Evaluator is the second thing the app asks of a model client: a reading of a
// written answer against a rubric. A client that cannot do this simply does not
// implement it, and written assessments are then not offered.
type Evaluator interface {
	EvaluateAnswer(ctx context.Context, set assess.WrittenSet, skillName, answer string) (llm.Evaluation, error)
}

// Input limits, in characters.
const (
	MaxTitleRunes = 120
	MaxTextRunes  = 12000
)

// InputError is a mistake the user can fix. Its message is shown to them.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

// Service is safe for concurrent use.
type Service struct {
	store   *store.Store
	tax     *taxonomy.Taxonomy
	live    Extractor // nil when no model is configured
	bank    *assess.Bank
	eval    Evaluator       // nil when written assessments are unavailable
	policy  learning.Policy // the estimate range used by deadline planning
	timeout time.Duration
	log     *slog.Logger
	mu      sync.Mutex // serialises path changes: read, compile and write as one step

	// Per goal, guarded by mu: how many extractions have started, and which of
	// them (by that count) last stored a live result. In memory only: the app is
	// one process.
	extractStarted map[int64]uint64
	liveSaved      map[int64]uint64

	flightMu sync.Mutex
	inflight map[string]bool // nonces of written answers being judged right now
}

// New builds a Service. live must be a nil interface, not a nil pointer, when
// no model is configured. timeout bounds one whole model call, retry included.
func New(st *store.Store, tax *taxonomy.Taxonomy, live Extractor, timeout time.Duration, log *slog.Logger) *Service {
	svc := &Service{store: st, tax: tax, live: live, bank: assess.Default(), timeout: timeout, log: log, inflight: map[string]bool{}, policy: learning.DefaultPolicy,
		extractStarted: map[int64]uint64{}, liveSaved: map[int64]uint64{}}
	svc.eval, _ = live.(Evaluator) // stays nil when there is no model or it cannot evaluate
	return svc
}

// CreateGoal saves the goal first and only then analyses it, so a failed model
// call cannot lose what the user typed.
func (s *Service) CreateGoal(ctx context.Context, profileID int64, kind learning.GoalKind, title, text string) (int64, error) {
	title = strings.TrimSpace(title)
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	switch {
	case !kind.Valid():
		return 0, &InputError{"Choose what kind of goal this is."}
	case title == "" || utf8.RuneCountInString(title) > MaxTitleRunes:
		return 0, &InputError{fmt.Sprintf("Give a title of up to %d characters.", MaxTitleRunes)}
	case text == "" || utf8.RuneCountInString(text) > MaxTextRunes:
		return 0, &InputError{fmt.Sprintf("Describe the goal in up to %d characters.", MaxTextRunes)}
	}

	id, err := s.store.CreateGoal(ctx, learning.Goal{
		ProfileID: profileID, Kind: kind, Title: title, Text: text, Source: learning.SourceNone, CreatedAt: time.Now(),
	})
	if err != nil {
		return 0, err
	}
	return id, s.Extract(ctx, id)
}

// Extract analyses a goal. A model failure is not returned as an error: it is
// recorded on the goal and keyword matching is used instead. An error here
// means the result could not be stored.
//
// Two extractions of one goal can overlap (a retry while another is running).
// The model call runs without the lock (M7 review R7), so what to write is
// decided only once the lock is held, from the goal as it is then, not as it
// was before the call (audit finding L-02):
//   - a failure never replaces a live result;
//   - a result never replaces a live result from an extraction started later;
//   - a live reply with no requirements never relabels earlier rows as live
//     (L-05): the rows keep the label of where they came from.
func (s *Service) Extract(ctx context.Context, goalID int64) error {
	goal, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return err
	}
	// If the user closes the page, the model call is cancelled but the outcome
	// is still saved.
	save := context.WithoutCancel(ctx)

	s.mu.Lock()
	s.extractStarted[goalID]++
	ticket := s.extractStarted[goalID]
	s.mu.Unlock()

	var reqs []learning.Requirement
	var notes []string
	var callErr error
	if s.live != nil {
		reqs, notes, callErr = s.extractLive(ctx, goal)
		if callErr != nil {
			// The outcome code, and the error in the client's own words: never a
			// value from the provider's reply (audit finding R-01).
			s.log.Warn("live extraction failed", "goal", goalID, "outcome", outcome(callErr), "error", callErr)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.liveSaved[goalID] > ticket {
		return nil // a later extraction already stored a live result: it stands
	}
	now, err := s.store.Goal(save, goalID)
	if err != nil {
		return err
	}
	wasLive := now.Source == learning.SourceLive
	switch {
	case s.live == nil && wasLive:
		return s.store.SetNote(save, goalID, learning.SourceLive,
			"No API key is configured, so no model was called. Your earlier results are unchanged.")
	case s.live == nil:
		return s.store.SaveExtraction(save, goalID, learning.SourceFallback,
			"No API key is configured, so no model was called.", fallbackRequirements(s.tax, goal.Text))
	case callErr == nil && len(reqs) > 0:
		if err := s.store.SaveExtraction(save, goalID, learning.SourceLive, strings.Join(notes, " "), reqs); err != nil {
			return err
		}
		s.liveSaved[goalID] = ticket
		return nil
	case callErr == nil && now.Source == learning.SourceFallback:
		notes = append(notes, "The live analysis found no technical requirements. The keyword matches below are kept, and are still keyword matches: review them, or add requirements by hand.")
		return s.store.SetNote(save, goalID, learning.SourceFallback, strings.Join(notes, " "))
	case callErr == nil && wasLive:
		notes = append(notes, "The latest analysis found no technical requirements. Your earlier results are unchanged.")
		return s.store.SetNote(save, goalID, learning.SourceLive, strings.Join(notes, " "))
	case callErr == nil:
		notes = append(notes, "The model found no technical requirements. Add them by hand if some are missing.")
		return s.store.SetNote(save, goalID, learning.SourceLive, strings.Join(notes, " "))
	case wasLive:
		// Never replace a model result with a weaker one.
		return s.store.SetNote(save, goalID, learning.SourceLive,
			"The retry failed: "+reason(callErr)+". Your earlier results are unchanged.")
	}
	return s.store.SaveExtraction(save, goalID, learning.SourceFallback,
		"The live analysis failed: "+reason(callErr)+". These are keyword matches instead.",
		fallbackRequirements(s.tax, goal.Text))
}

// extractLive calls the model, validates the answer and records the usage.
func (s *Service) extractLive(ctx context.Context, goal learning.Goal) ([]learning.Requirement, []string, error) {
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	start := time.Now()
	got, err := s.live.ExtractRequirements(callCtx, goal.Kind, goal.Text, s.tax.Skills())

	var reqs []learning.Requirement
	var notes []string
	if err == nil {
		reqs, notes, err = learning.Build(got.Candidates, goal.Text, s.tax)
		if err != nil {
			err = fmt.Errorf("%w: %w", llm.ErrInvalidResponse, err)
		}
	}

	recordErr := s.store.RecordCall(context.WithoutCancel(ctx), store.Call{
		Operation:    "extract",
		Model:        s.live.Model(),
		Outcome:      outcome(err),
		InputTokens:  got.Usage.InputTokens,
		OutputTokens: got.Usage.OutputTokens,
		Duration:     time.Since(start),
		At:           start,
	})
	if recordErr != nil {
		s.log.Error("could not record model usage", "error", recordErr)
	}
	return reqs, notes, err
}

// failures maps each error category to its usage-log code.
var failures = []struct {
	err  error
	code string
}{
	{llm.ErrTimeout, "timeout"},
	{llm.ErrRateLimited, "rate_limited"},
	{llm.ErrUnavailable, "unavailable"},
	{llm.ErrAuth, "auth"},
	{llm.ErrBadRequest, "bad_request"},
	{llm.ErrTooLarge, "too_large"},
	{llm.ErrInvalidResponse, "invalid_response"},
	{llm.ErrTruncated, "truncated"},
	{llm.ErrRefused, "refused"},
	{llm.ErrCallLimit, "call_limit"},
	{context.Canceled, "cancelled"},
}

func outcome(err error) string {
	if err == nil {
		return "ok"
	}
	for _, f := range failures {
		if errors.Is(err, f.err) {
			return f.code
		}
	}
	return "error"
}

// reason is safe to show: it is our own wording, never the provider's.
func reason(err error) string {
	for _, f := range failures {
		if errors.Is(err, f.err) {
			if errors.Is(f.err, context.Canceled) {
				return "the request was cancelled"
			}
			return f.err.Error()
		}
	}
	return "an unexpected error occurred"
}

// Skills lists the skills a user can pick from.
func (s *Service) Skills() []taxonomy.Skill { return s.tax.Skills() }

// Judgement is what the user decides about a requirement.
type Judgement struct {
	Concept    learning.Level
	Practice   learning.Level
	Importance learning.Importance
	AltGroup   int // 0 for none, KeepGroup to leave the current group alone
}

// KeepGroup tells UpdateRequirement not to change the alternative group.
const KeepGroup = -1

func (j Judgement) check() error {
	if !j.Concept.Valid() || !j.Practice.Valid() || !j.Importance.Valid() {
		return &InputError{"Choose valid levels and importance."}
	}
	if j.AltGroup < KeepGroup || j.AltGroup > learning.MaxAltGroup {
		return &InputError{fmt.Sprintf("Choose an alternative group from 1 to %d, or none.", learning.MaxAltGroup)}
	}
	return nil
}

// AddRequirement adds a skill by name; unknown names become custom skills.
func (s *Service) AddRequirement(ctx context.Context, goalID int64, name string, j Judgement) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	if err := j.check(); err != nil {
		return err
	}
	if _, err := s.store.Goal(ctx, goalID); err != nil {
		return err
	}
	name = strings.Join(strings.Fields(name), " ")
	skill, ok := s.tax.Resolve(name)
	if !ok && utf8.RuneCountInString(name) <= 60 {
		skill, ok = taxonomy.CustomSkill(name)
	}
	if !ok {
		return &InputError{"Enter a skill name of up to 60 characters."}
	}
	return s.store.AddRequirement(ctx, goalID, learning.Requirement{
		Skill: skill.ID, Name: skill.Name, Concept: j.Concept, Practice: j.Practice,
		Importance: j.Importance, Origin: learning.Manual, AltGroup: max(j.AltGroup, 0),
	})
}

// UpdateRequirement stores the user's correction.
func (s *Service) UpdateRequirement(ctx context.Context, goalID, reqID int64, j Judgement) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	if err := j.check(); err != nil {
		return err
	}
	return s.store.UpdateRequirement(ctx, goalID, reqID, j.Concept, j.Practice, j.Importance, j.AltGroup)
}

// RemoveRequirement removes a requirement.
func (s *Service) RemoveRequirement(ctx context.Context, goalID, reqID int64) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	return s.store.RemoveRequirement(ctx, goalID, reqID)
}
