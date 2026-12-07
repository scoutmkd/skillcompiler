package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
)

// AnswerError is a problem with the written answer itself, such as its length.
// The page is shown again with the text kept; nothing is recorded or sent.
type AnswerError struct{ Message string }

func (e *AnswerError) Error() string { return e.Message }

// WrittenInput is a submitted written answer.
type WrittenInput struct {
	StepID string
	SetID  string
	Nonce  string
	Answer string
	// Version is the rubric version the form showed. Zero means the caller
	// showed no form (in-process use); the web handler always sends it.
	Version int
}

// IsWritten reports whether an assessment ID names a written set.
func (s *Service) IsWritten(id string) bool {
	_, ok := s.bank.Written(id)
	return ok
}

// WrittenAvailable reports whether written assessments can be taken: they need a
// live model, and without one the keyed assessment is the only way.
func (s *Service) WrittenAvailable() bool { return s.eval != nil }

// SubmitWritten has a model read a written answer against its rubric, checks the
// reading, and lets the program decide the result.
//
//   - The model only says which criteria the answer meets, with a quotation each.
//     Judge validates all of it; the outcome comes from learning.ScoreRubric.
//   - The model never writes evidence and never changes the path.
//   - If the answer cannot be judged for any reason (no answer from the service,
//     an unusable reading, a refusal, an unsure reading) an unscored attempt is
//     stored: the answer is kept, no evidence is written and no level changes.
//   - s.mu is not held during the model call, which can take many seconds. The
//     nonce is claimed instead, so a second click on the same form does not call
//     the model again.
func (s *Service) SubmitWritten(ctx context.Context, goalID int64, in WrittenInput) (learning.Attempt, error) {
	if !validNonce(in.Nonce) {
		return learning.Attempt{}, &InputError{"This form is out of date. Open the assessment again from your path."}
	}
	set, ok := s.bank.Written(in.SetID)
	if !ok {
		return learning.Attempt{}, &InputError{"That written assessment does not exist."}
	}
	if s.eval == nil {
		return learning.Attempt{}, &InputError{assess.FailureFor("unavailable_key").Text + " Take the multiple-choice assessment instead."}
	}
	text, err := assess.CleanAnswer(in.Answer)
	if err != nil {
		return learning.Attempt{}, &AnswerError{answerProblem(err)}
	}

	// The nonce is claimed before the saved attempts are searched, and released
	// only after this submission's attempt is saved. So a second submission of
	// the same form either finds the nonce taken or, once it is free, finds the
	// saved attempt: it can never reach the model too (audit finding L-03).
	if !s.holdNonce(in.Nonce) {
		return learning.Attempt{}, &InputError{"This answer is already being judged. Wait for the result instead of sending it again."}
	}
	defer s.releaseNonce(in.Nonce)

	g, name, prior, err := s.prepareWritten(ctx, goalID, set, in.Nonce, in.StepID, in.Version)
	if err != nil || prior != nil {
		if prior != nil {
			return *prior, nil
		}
		return learning.Attempt{}, err
	}
	testHookAfterLookup()

	verdict, code, usedModel := s.judge(ctx, set, name, text)

	attempt := learning.Attempt{
		Profile: g.ProfileID, Goal: goalID, Skill: set.Skill, Name: name, Aspect: set.Aspect, Level: set.Level,
		ProbeSet: set.ID, Version: set.Version, Format: learning.FormatRubric, Nonce: in.Nonce,
		Answers: []learning.Answer{{Question: learning.WrittenAnswerKey, Option: text}},
		Total:   len(set.Criteria), Method: learning.RubricMethod,
	}
	detail := learning.RubricDetail{Model: usedModel}
	note := ""
	if code != "" {
		attempt.Outcome, attempt.Failure = learning.OutcomeUnscored, code
	} else {
		attempt.Outcome = verdict.Outcome
		for _, r := range verdict.Results {
			if r.Met {
				attempt.Correct++
			}
		}
		detail.Criteria, detail.Feedback, detail.Flagged, detail.Capped = verdict.Results, verdict.Feedback, verdict.Flagged, verdict.Capped
		note = fmt.Sprintf("Written answer, %d of %d points met, rubric %s v%d (AI-assisted reading, outcome set by rule)",
			attempt.Correct, attempt.Total, set.ID, set.Version)
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return learning.Attempt{}, fmt.Errorf("encode detail: %w", err)
	}
	attempt.Detail = string(raw)

	s.mu.Lock()
	defer s.mu.Unlock()
	// The goal may have changed while the model was working: persist reads it afresh.
	g, err = s.store.Goal(context.WithoutCancel(ctx), goalID)
	if err != nil {
		return learning.Attempt{}, err
	}
	return s.persist(context.WithoutCancel(ctx), g, attempt, note)
}

// testHookAfterLookup runs once a submission has found no saved attempt for its
// nonce, just before the model call. Tests replace it to pause a submission at
// that point; it does nothing otherwise.
var testHookAfterLookup = func() {}

func answerProblem(err error) string {
	if errors.Is(err, assess.ErrAnswerLength) {
		return err.Error()
	}
	return "That answer cannot be assessed."
}

// prepareWritten checks the goal and returns the requirement's name. When the
// same form was already submitted it returns that attempt instead. The caller
// holds the nonce.
func (s *Service) prepareWritten(ctx context.Context, goalID int64, set assess.WrittenSet, nonce, stepID string, version int) (learning.Goal, string, *learning.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return learning.Goal{}, "", nil, err
	}
	if prior, found, err := s.store.AttemptByNonce(ctx, g.ProfileID, nonce); err != nil {
		return learning.Goal{}, "", nil, err
	} else if found {
		if prior.Goal != goalID || prior.ProbeSet != set.ID {
			return learning.Goal{}, "", nil, &InputError{"This form was already used for something else. Open the assessment again from your path."}
		}
		return g, "", &prior, nil
	}
	if err := checkVersion(version, set.Version); err != nil {
		return learning.Goal{}, "", nil, err
	}
	name, err := s.openCheck(ctx, goalID, set.Skill, set.Aspect, set.Level, stepID)
	if err != nil {
		return learning.Goal{}, "", nil, err
	}
	return g, name, nil, nil
}

func (s *Service) holdNonce(nonce string) bool {
	s.flightMu.Lock()
	defer s.flightMu.Unlock()
	if s.inflight[nonce] {
		return false
	}
	s.inflight[nonce] = true
	return true
}

func (s *Service) releaseNonce(nonce string) {
	s.flightMu.Lock()
	defer s.flightMu.Unlock()
	delete(s.inflight, nonce)
}

// judge makes the model call and validates the reading. It returns a failure
// code, empty on success, and the model used. The call is bounded by the
// service timeout; a closed page cancels it, and the attempt is still stored.
func (s *Service) judge(ctx context.Context, set assess.WrittenSet, skill, text string) (assess.Verdict, string, string) {
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	start := time.Now()
	got, err := s.eval.EvaluateAnswer(callCtx, set, skill, text)
	var verdict assess.Verdict
	code := ""
	if err == nil {
		var judgeErr *assess.JudgeError
		verdict, err = assess.Judge(set, text, got.Judgement)
		if errors.As(err, &judgeErr) {
			code = judgeErr.Code
		}
	}
	if err != nil && code == "" {
		code = outcome(err)
	}
	if code != "" {
		s.log.Warn("written answer could not be scored", "set", set.ID, "code", code)
	}

	model := s.live.Model() // eval is only set when live is
	usage := code
	if usage == "" {
		usage = "ok"
	}
	if recordErr := s.store.RecordCall(context.WithoutCancel(ctx), store.Call{
		Operation: "evaluate", Model: model, Outcome: usage,
		InputTokens: got.Usage.InputTokens, OutputTokens: got.Usage.OutputTokens,
		Duration: time.Since(start), At: start,
	}); recordErr != nil {
		s.log.Error("could not record model usage", "error", recordErr)
	}
	return verdict, code, model
}
