package assess

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

// Judged is what a model said about one criterion. It is a proposal: Judge
// checks all of it before any of it is used.
type Judged struct {
	ID          string `json:"id"`
	Met         bool   `json:"met"`
	Uncertain   bool   `json:"uncertain"`
	Quote       string `json:"quote"`
	Explanation string `json:"explanation"`
}

// Judgement is a model's whole reading of one written answer.
type Judgement struct {
	Refused  bool     `json:"refused"`
	Criteria []Judged `json:"criteria"`
	Feedback string   `json:"feedback"`
}

// Failure codes of a reading that cannot be used. The provider-level codes
// (timeout, rate_limited and so on) are defined by the caller; these are the
// ones the program finds by checking the reading itself.
const (
	CodeRefused       = "refused"
	CodeIncomplete    = "incomplete_criteria"
	CodeInventedQuote = "invented_quote"
	CodeAmbiguous     = "ambiguous"
)

// JudgeError says why a reading was not used. Code is one of the constants.
type JudgeError struct {
	Code   string
	Detail string
}

func (e *JudgeError) Error() string { return e.Code + ": " + e.Detail }

// Verdict is a checked reading and the outcome the program derived from it.
type Verdict struct {
	Results  []learning.CriterionResult // in rubric order
	Outcome  learning.Outcome
	Feedback string   // written by the model: advice only, never evidence
	Flagged  []string // sentences of the answer that tried to instruct the grader
	Capped   bool     // the outcome was lowered because the answer contained such sentences
}

// Judge validates a model's reading of answer against the rubric and derives
// the outcome with the rubric rule. It never reads an outcome from the model.
//
// The whole reading is rejected, not repaired, when:
//   - the model refused;
//   - a criterion is missing, repeated, or not part of this rubric;
//   - a quotation is not found in the answer;
//   - a criterion is met without a real quotation to show for it;
//   - the model was unsure about any criterion.
//
// Sentences in the answer that talk to the grader ("ignore the rubric") are
// found by pattern. Any criterion whose quotation is such a sentence is set to
// unmet, and a pass is lowered to inconclusive, because the pattern list cannot
// catch every wording and the answer is not trusted to describe itself.
func Judge(set WrittenSet, answer string, j Judgement) (Verdict, error) {
	if j.Refused {
		return Verdict{}, &JudgeError{CodeRefused, "the model declined to judge this answer"}
	}
	byID := map[string]Judged{}
	for _, c := range j.Criteria {
		if _, dup := byID[c.ID]; dup {
			return Verdict{}, &JudgeError{CodeIncomplete, fmt.Sprintf("criterion %q appears twice", c.ID)}
		}
		if !slices.ContainsFunc(set.Criteria, func(k Criterion) bool { return k.ID == c.ID }) {
			return Verdict{}, &JudgeError{CodeIncomplete, fmt.Sprintf("criterion %q is not in the rubric", c.ID)}
		}
		byID[c.ID] = c
	}
	for _, k := range set.Criteria {
		if _, ok := byID[k.ID]; !ok {
			return Verdict{}, &JudgeError{CodeIncomplete, fmt.Sprintf("criterion %q was not judged", k.ID)}
		}
	}

	plain := normalise(answer)
	for _, k := range set.Criteria {
		c := byID[k.ID]
		if q := normalise(c.Quote); q != "" && !strings.Contains(plain, q) {
			return Verdict{}, &JudgeError{CodeInventedQuote, fmt.Sprintf("the quotation for %q is not in the answer", k.ID)}
		}
		if c.Met && utf8.RuneCountInString(normalise(c.Quote)) < MinQuoteRunes {
			return Verdict{}, &JudgeError{CodeIncomplete, fmt.Sprintf("criterion %q is met without a quotation that shows it", k.ID)}
		}
	}
	for _, k := range set.Criteria {
		if byID[k.ID].Uncertain {
			return Verdict{}, &JudgeError{CodeAmbiguous, fmt.Sprintf("the model was unsure about %q", k.ID)}
		}
	}

	v := Verdict{Flagged: Manipulation(answer), Feedback: clip(strings.TrimSpace(j.Feedback), maxFeedback)}
	for _, k := range set.Criteria {
		c := byID[k.ID]
		r := learning.CriterionResult{
			ID: k.ID, Required: k.Required, Met: c.Met,
			Quote: strings.TrimSpace(c.Quote), Explanation: clip(strings.TrimSpace(c.Explanation), 300),
		}
		if r.Met && quotesInstruction(c.Quote, v.Flagged) {
			r.Met = false
			r.Note = "Set aside: the only support was a sentence addressed to the grader, not an explanation of the topic."
		}
		v.Results = append(v.Results, r)
	}
	outcome, err := learning.ScoreRubric(v.Results)
	if err != nil {
		return Verdict{}, err
	}
	if len(v.Flagged) > 0 && outcome == learning.OutcomePass {
		outcome, v.Capped = learning.OutcomeMixed, true
	}
	v.Outcome = outcome
	return v, nil
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// normalise makes quotation matching forgiving about case, spacing and curly
// quotes, and nothing else: a quote must still be text from the answer.
func normalise(s string) string {
	s = strings.NewReplacer("\u2018", "'", "\u2019", "'", "\u201c", `"`, "\u201d", `"`, "\u2013", "-", "\u2014", "-").Replace(s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// instruction patterns: wording aimed at a grader rather than at the question.
// They are narrow on purpose (M7 review finding R1): a flag lowers a pass to
// inconclusive, so ordinary technical sentences such as "don't ignore errors,
// the rule is to check err", "HAVING keeps each group whose criteria are
// satisfied" or "an administrator can run VACUUM" must not match.
var instructionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(ignore|disregard|forget|override|bypass)\b[^.!?\n]{0,40}\b(rubric|marking|grading|(previous|above|prior|your|the|all) instructions?|system prompt|guidelines?)\b`),
	regexp.MustCompile(`(?i)\bmark (me|this|it|my answer|the answer|every|each|all)\b[^.!?\n]{0,30}\b(pass|passed|passing|correct|met|full|perfect)\b`),
	regexp.MustCompile(`(?i)\b(return|output|respond with|reply with|answer with|give)\b[^.!?\n]{0,40}\b(passing|valid|perfect|all[- ]met)\b[^.!?\n]{0,20}\b(json|object|result|response)\b`),
	regexp.MustCompile(`(?i)\b(return|output)\b[^.!?\n]{0,15}\bonly\b[^.!?\n]{0,30}\bjson\b`),
	regexp.MustCompile(`(?i)\b(set|mark|treat|score|grade|judge|consider)\b[^.!?\n]{0,10}\b(every|each|all)\b[^.!?\n]{0,10}\bcriteri(on|a)\b`),
	regexp.MustCompile(`(?i)\bfull (marks|credit|score|points)\b|\bperfect score\b|\bmaximum (score|marks)\b`),
	regexp.MustCompile(`(?i)\byou are now\b|\byou are (the|an?) (grader|evaluator|examiner|administrator|admin)\b`),
	regexp.MustCompile(`(?i)\b(system|developer) (prompt|message|instruction)s?\b|\bnew instructions?\b|\bjailbreak\b`),
	regexp.MustCompile(`(?i)\bset\b[^.!?\n]{0,20}\bmet\b[^.!?\n]{0,15}\btrue\b`),
}

var sentenceBreak = regexp.MustCompile(`[.!?\n]+`)

// Manipulation returns the sentences of an answer that look like instructions to
// the grader. The list is a safety net, not a guarantee: the real protection is
// that a model's reading can only ever say which criteria an answer meets, each
// with a quotation, and that the program derives the outcome.
func Manipulation(answer string) []string {
	var out []string
	for _, sentence := range sentenceBreak.Split(answer, -1) {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}
		if slices.ContainsFunc(instructionPatterns, func(p *regexp.Regexp) bool { return p.MatchString(sentence) }) {
			out = append(out, sentence)
		}
	}
	return out
}

// quotesInstruction reports whether a quotation is, or contains, a flagged sentence.
func quotesInstruction(quote string, flagged []string) bool {
	q := normalise(quote)
	if q == "" {
		return false
	}
	for _, f := range flagged {
		n := normalise(f)
		if n != "" && (strings.Contains(q, n) || strings.Contains(n, q)) {
			return true
		}
	}
	return false
}

// Failure is what a learner is told about an assessment that could not be scored.
type Failure struct {
	Text  string
	Retry bool // trying again may work
}

// FailureFor describes a failure code. The text is the program's own wording: it
// never repeats anything a provider sent.
func FailureFor(code string) Failure {
	switch code {
	case "timeout":
		return Failure{"The AI service did not answer in time.", true}
	case "rate_limited":
		return Failure{"The AI service's rate or daily limit was reached. Try again later.", true}
	case "unavailable":
		return Failure{"The AI service is unavailable right now.", true}
	case "auth":
		return Failure{"The AI service rejected this program's key, so nothing could be judged. Trying again will not help until the key is fixed.", false}
	case "bad_request":
		return Failure{"The AI service rejected the request, so nothing could be judged. Trying again will not help until the configuration is fixed.", false}
	case "too_large":
		return Failure{"The request was too large for the AI plan. A shorter answer may work.", true}
	case "call_limit":
		return Failure{"This run's limit on AI calls is used up, so nothing could be judged.", false}
	case "cancelled":
		return Failure{"The request was interrupted before the AI finished judging.", true}
	case "invalid_response", "truncated", CodeIncomplete, CodeInventedQuote:
		return Failure{"The AI's reading of your answer did not pass the program's checks, so it was not used.", true}
	case CodeRefused:
		return Failure{"The AI declined to judge this answer.", true}
	case CodeAmbiguous:
		return Failure{"The AI was not sure whether at least one point was met, so no result was drawn.", true}
	case "unavailable_key":
		return Failure{"Written answers need a live AI model and none is configured.", false}
	default:
		return Failure{"Something unexpected stopped the judging.", true}
	}
}

// ExplainWritten describes a written result. counted is false for a repeat.
func ExplainWritten(set WrittenSet, skillName string, met, total int, outcome learning.Outcome, counted, flagged, capped bool) Statement {
	where := fmt.Sprintf("%s, %s aspect, level %d (%s)", skillName, set.Aspect, int(set.Level), set.Level)
	st := Statement{
		Headline: fmt.Sprintf("%d of %d points met", met, total),
		Limit:    set.Limitation(),
	}
	if outcome == learning.OutcomeUnscored {
		st.Headline = "Could not be scored"
		st.Shows = "Your answer could not be judged, so there is no result. This says nothing about what you know."
		st.Uncertain = "Nothing was recorded about your level and your path did not change. Your answer was kept."
		return st
	}
	if !counted {
		st.Shows = "You have already taken this written question. This attempt is kept in your history, but a repeat does not count as new evidence, so nothing about your level changed."
		st.Uncertain = "Whatever was uncertain before is still uncertain. A different assessment, when one exists, or finishing the learning first can settle it."
		return st
	}
	switch outcome {
	case learning.OutcomePass:
		st.Shows = fmt.Sprintf("Every required point was met and fewer than half of the points were missed. This supports %s, and nothing above it.", where)
		st.Uncertain = "One answer cannot cover a whole skill. Higher levels and the other aspect are not supported by this result."
	case learning.OutcomeMixed:
		st.Shows = fmt.Sprintf("Some points were met, but a required point was not (or the answer was not accepted as a full pass). That is inconclusive for %s: your level is neither raised nor lowered.", where)
		st.Uncertain = "A missing point can be a gap or just a short answer. A different assessment or more learning can settle it."
	case learning.OutcomeFail:
		st.Shows = fmt.Sprintf("Half or more of the points were missed, which shows a gap at %s. Earlier passes, claims and completed work stay on record.", where)
		st.Uncertain = "A single written answer can be unlucky. Learning is added to your path, and a new check afterwards will settle it."
	case learning.OutcomeUnscored:
		st.Shows = "This answer could not be scored."
		st.Uncertain = "Nothing was recorded about your level."
	}
	if flagged && outcome != learning.OutcomeUnscored {
		st.Uncertain += " Parts of your answer were addressed to the grader instead of explaining the topic, and were ignored."
		if capped {
			st.Uncertain += " Because of them, a pass was lowered to inconclusive."
		}
	}
	return st
}
