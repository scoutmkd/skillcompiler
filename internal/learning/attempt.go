package learning

import (
	"errors"
	"fmt"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Format is how an assessment is answered and scored.
type Format string

// The formats. A keyed assessment is scored against a stored answer key; a
// rubric assessment is a written answer judged against fixed criteria.
const (
	FormatKeyed  Format = "keyed"
	FormatRubric Format = "rubric"
)

// Outcome is what an assessment concluded. Unscored means the answer could not
// be judged (a provider or system failure): it is not a result about the
// developer and never becomes evidence.
type Outcome string

// The outcomes.
const (
	OutcomePass     Outcome = "pass"
	OutcomeMixed    Outcome = "mixed"
	OutcomeFail     Outcome = "fail"
	OutcomeUnscored Outcome = "unscored"
)

// Kind is the evidence record an outcome produces.
func (o Outcome) Kind() (EvidenceKind, bool) {
	switch o {
	case OutcomePass:
		return Pass, true
	case OutcomeMixed:
		return Mixed, true
	case OutcomeFail:
		return Fail, true
	case OutcomeUnscored:
		return "", false
	default:
		return "", false
	}
}

// KeyedQuestions is the number of questions in a keyed probe set.
const KeyedQuestions = 3

// KeyedMethod names the scoring rule, so a stored attempt says how it was scored.
const KeyedMethod = "keyed: 3 of 3 correct passes, 2 is inconclusive, 0 or 1 fails"

// ErrBadScore means the counts cannot come from a keyed probe set.
var ErrBadScore = errors.New("invalid keyed score")

// ScoreKeyed applies the keyed rule of docs/DESIGN.md: all three correct passes,
// two is inconclusive, zero or one fails.
func ScoreKeyed(correct, total int) (Outcome, error) {
	if total != KeyedQuestions || correct < 0 || correct > total {
		return "", fmt.Errorf("%w: %d of %d", ErrBadScore, correct, total)
	}
	switch correct {
	case total:
		return OutcomePass, nil
	case total - 1:
		return OutcomeMixed, nil
	default:
		return OutcomeFail, nil
	}
}

// Answer is one submitted answer: an option for a question of a keyed set.
type Answer struct {
	Question string `json:"q"`
	Option   string `json:"a"`
}

// Attempt is one recorded assessment. It is immutable once stored and says which
// probe set produced which evidence record.
type Attempt struct {
	ID       int64
	Profile  int64
	Goal     int64 // the opportunity it was taken for
	StepID   string
	Skill    taxonomy.ID
	Name     string
	Aspect   Aspect
	Level    Level
	ProbeSet string
	Version  int
	Format   Format
	Nonce    string // identifies one submission, so a repeated post is recognised
	Answers  []Answer
	Correct  int
	Total    int
	Outcome  Outcome
	Method   string
	Evidence int64 // the evidence record it produced; 0 when unscored
	Counted  bool  // false: a repeat of a probe set already used, recorded but not counted
	Failure  string
	Detail   string // criterion results of a written assessment, as JSON
	// SeqBefore is the path version the developer saw. SeqAfter is the newest
	// version once the attempt was stored: equal to SeqBefore when the path did
	// not change, and 0 when the goal had no path.
	SeqBefore, SeqAfter int
	At                  time.Time
}

// Attempted reports whether a probe set already counted for this skill aspect.
func (s AspectState) Attempted(ref string) bool { return s.attempted[ref] }

// TotalMinutes is the estimated time of every step, checks included.
func (p Plan) TotalMinutes() int {
	total := 0
	for _, s := range p.Steps {
		total += s.Minutes
	}
	return total
}

// CriterionResult is one rubric criterion as judged for a written answer.
type CriterionResult struct {
	ID          string `json:"id"`
	Required    bool   `json:"required"`
	Met         bool   `json:"met"`
	Quote       string `json:"quote,omitempty"`
	Explanation string `json:"explanation,omitempty"`
	Note        string `json:"note,omitempty"` // set by the program, e.g. when it set a judgement aside
}

// RubricMethod names the rule that turns criterion results into an outcome.
const RubricMethod = "rubric: the model judges each criterion; this rule decides the outcome"

// ScoreRubric applies the rubric rule of docs/DESIGN.md. The model only says
// whether each criterion was met; the outcome comes from here:
//
//   - fail when half or more of the criteria are unmet;
//   - otherwise pass when every required criterion is met;
//   - otherwise inconclusive.
//
// So a pass needs all required criteria and fewer than half unmet; nothing a
// model says about the outcome itself is ever read.
func ScoreRubric(results []CriterionResult) (Outcome, error) {
	if len(results) == 0 {
		return "", fmt.Errorf("%w: no criteria", ErrBadScore)
	}
	unmet, requiredUnmet := 0, 0
	for _, r := range results {
		if !r.Met {
			unmet++
			if r.Required {
				requiredUnmet++
			}
		}
	}
	switch {
	case unmet*2 >= len(results):
		return OutcomeFail, nil
	case requiredUnmet == 0:
		return OutcomePass, nil
	default:
		return OutcomeMixed, nil
	}
}

// WrittenAnswerKey is the Answer.Question under which a written answer is stored.
const WrittenAnswerKey = "answer"

// RubricDetail is what a written assessment keeps besides the outcome: the
// per-criterion results the rule was applied to, and what the program noticed.
// It is stored as JSON in Attempt.Detail.
type RubricDetail struct {
	Criteria []CriterionResult `json:"criteria,omitempty"`
	Feedback string            `json:"feedback,omitempty"` // written by the model: advice, never evidence
	Flagged  []string          `json:"flagged,omitempty"`  // sentences addressed to the grader
	Capped   bool              `json:"capped,omitempty"`   // a pass was lowered because of them
	Model    string            `json:"model,omitempty"`
}

// WrittenText returns the written answer of a rubric attempt.
func (a Attempt) WrittenText() string {
	for _, x := range a.Answers {
		if x.Question == WrittenAnswerKey {
			return x.Option
		}
	}
	return ""
}
