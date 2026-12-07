package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// ErrIncomplete is returned when a submission leaves a question unanswered. The
// page is shown again with the answers already chosen; nothing is recorded.
var ErrIncomplete = &InputError{"Answer every question before you submit."}

// SetStatus is one probe set offered for a check, and whether this profile has
// already taken it.
type SetStatus struct {
	Set     assess.ProbeSet
	Taken   bool
	Outcome learning.Outcome // of the first attempt, when taken
}

// AssessmentView is what the page for taking a check needs.
type AssessmentView struct {
	Goal      learning.Goal
	Profile   learning.Profile
	Step      learning.Step
	Available bool   // a curated probe set exists for exactly this step
	Why       string // when not available: an honest statement of what is missing
	Set       assess.ProbeSet
	Questions []assess.QuestionView
	Sets      []SetStatus
	Repeat    bool // the chosen set was taken before: it will be recorded but not count
	Nonce     string
	Limit     string
	Selected  map[string]string // answers already chosen, kept when the page is shown again

	// Written assessments. Written is set when the page is for a written question.
	Written     *assess.WrittenSet
	WSets       []WrittenStatus
	AIReady     bool   // a live model is configured, so written answers can be judged
	Draft       string // the text of an answer to keep in the box (a retry, or an answer to fix)
	RetryOf     int64  // the attempt that could not be scored, when retrying
	MinAnswer   int
	MaxAnswer   int
	KeyedNotice string // shown with a written question: the keyed alternative is not equivalent
}

// WrittenStatus is one written set offered for a check.
type WrittenStatus struct {
	Set     assess.WrittenSet
	Taken   bool
	Outcome learning.Outcome
}

// newNonce returns a random token that identifies one submission of one form.
func newNonce() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("make nonce: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func validNonce(n string) bool {
	if len(n) != 32 {
		return false
	}
	_, err := hex.DecodeString(n)
	return err == nil
}

// takenSets maps each probe set the profile has taken to its first outcome.
func takenSets(attempts []learning.Attempt) map[string]learning.Outcome {
	out := map[string]learning.Outcome{}
	for _, a := range slices.Backward(attempts) { // oldest first
		if _, seen := out[a.ProbeSet]; !seen && a.Outcome != learning.OutcomeUnscored {
			out[a.ProbeSet] = a.Outcome
		}
	}
	return out
}

// verifyStep finds a check on the goal's current path.
func (s *Service) verifyStep(ctx context.Context, goalID int64, stepID string) (learning.Goal, learning.Step, error) {
	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return learning.Goal{}, learning.Step{}, err
	}
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return learning.Goal{}, learning.Step{}, err
	}
	step, found := learning.Step{}, false
	if have {
		step, found = latest.Plan.Step(stepID)
	}
	if !found || step.Kind != learning.StepVerify {
		return learning.Goal{}, learning.Step{}, &InputError{"That check is not on your current path. Open your path again and choose it there."}
	}
	return g, step, nil
}

// Assessment prepares the page for taking the check on a verify step. When no
// probe set exists it says so plainly instead of offering anything in its place.
func (s *Service) Assessment(ctx context.Context, goalID int64, stepID, setID string) (AssessmentView, error) {
	g, step, err := s.verifyStep(ctx, goalID, stepID)
	if err != nil {
		return AssessmentView{}, err
	}
	profile, err := s.store.Profile(ctx, g.ProfileID)
	if err != nil {
		return AssessmentView{}, err
	}
	v := AssessmentView{Goal: g, Profile: profile, Step: step, Limit: assess.Limitation(step.Aspect)}

	sets := s.bank.For(step.Skill, step.Aspect, step.Target)
	wsets := s.bank.WrittenFor(step.Skill, step.Aspect, step.Target)
	if len(sets) == 0 && len(wsets) == 0 {
		v.Why = s.unsupported(step)
		return v, nil
	}
	attempts, err := s.store.Attempts(ctx, g.ProfileID)
	if err != nil {
		return AssessmentView{}, err
	}
	taken := takenSets(attempts)
	for _, set := range sets {
		outcome, was := taken[set.ID]
		v.Sets = append(v.Sets, SetStatus{Set: set, Taken: was, Outcome: outcome})
	}
	for _, set := range wsets {
		outcome, was := taken[set.ID]
		v.WSets = append(v.WSets, WrittenStatus{Set: set, Taken: was, Outcome: outcome})
	}
	v.AIReady, v.MinAnswer, v.MaxAnswer = s.eval != nil, assess.MinAnswerRunes, assess.MaxAnswerRunes
	v.Available = true
	if v.Nonce, err = newNonce(); err != nil {
		return AssessmentView{}, err
	}

	// Which set is shown: the one asked for, else the first keyed set not yet taken.
	asked := slices.IndexFunc(v.WSets, func(x WrittenStatus) bool { return x.Set.ID == setID })
	if setID != "" && asked >= 0 || len(v.Sets) == 0 {
		asked = max(asked, 0)
		set := v.WSets[asked].Set
		v.Written, v.Repeat = &set, v.WSets[asked].Taken
		v.Limit = set.Limitation()
		if len(v.Sets) > 0 {
			v.KeyedNotice = "The multiple-choice assessment is a different kind of evidence: it is scored by an answer key, not read by AI. It is not equivalent to this one, and the two count separately."
		}
		return v, nil
	}
	var chosen int
	switch {
	case setID != "":
		chosen = slices.IndexFunc(v.Sets, func(x SetStatus) bool { return x.Set.ID == setID })
		if chosen < 0 {
			return AssessmentView{}, &InputError{"That assessment does not belong to this check."}
		}
	default:
		chosen = slices.IndexFunc(v.Sets, func(x SetStatus) bool { return !x.Taken })
		if chosen < 0 {
			chosen = 0
		}
	}
	v.Set, v.Repeat = v.Sets[chosen].Set, v.Sets[chosen].Taken
	v.Questions = v.Set.Views()
	return v, nil
}

// RetryView prepares the page for answering again after an attempt that could not
// be scored, with the earlier answer kept in the box and a fresh form token.
func (s *Service) RetryView(ctx context.Context, goalID, attemptID int64) (AssessmentView, error) {
	a, err := s.store.Attempt(ctx, attemptID)
	if err != nil {
		return AssessmentView{}, err
	}
	if a.Goal != goalID || a.Format != learning.FormatRubric || a.Outcome != learning.OutcomeUnscored {
		return AssessmentView{}, &InputError{"That answer cannot be retried."}
	}
	v, err := s.Assessment(ctx, goalID, a.StepID, a.ProbeSet)
	if err != nil {
		return AssessmentView{}, err
	}
	v.Draft, v.RetryOf = a.WrittenText(), a.ID
	return v, nil
}

// unsupported explains why a check cannot be taken. It never offers a generic
// substitute and never treats the requirement as verified.
func (s *Service) unsupported(step learning.Step) string {
	var elsewhere []string
	for l := learning.LevelAware; l <= learning.LevelProficient; l++ {
		if l != step.Target && len(s.bank.For(step.Skill, step.Aspect, l)) > 0 {
			elsewhere = append(elsewhere, fmt.Sprintf("%d", int(l)))
		}
	}
	why := fmt.Sprintf("There is no curated assessment for %s (%s) at level %d yet. This check stays open and %s is not verified. "+
		"Nothing here will mark it as verified, and a general-purpose quiz would not test this skill, so none is offered.",
		step.Name, step.Aspect, int(step.Target), step.Name)
	if len(elsewhere) > 0 {
		why += " Assessments for this skill and aspect exist at level " + strings.Join(elsewhere, " and ") +
			", but a result at another level does not stand in for level " + fmt.Sprint(int(step.Target)) + "."
	}
	return why
}

// SubmitInput is a submitted assessment form.
type SubmitInput struct {
	StepID  string
	SetID   string
	Nonce   string
	Answers map[string]string // question ID to option ID
	// Version is the set version the form showed. Zero means the caller showed
	// no form (in-process use); the web handler always sends it.
	Version int
}

// checkVersion refuses a form shown for another version of a set than the one
// that would score it now (audit finding A-03). It runs after the nonce check,
// so a form that was already saved still returns its saved attempt.
func checkVersion(form, current int) error {
	if form != 0 && form != current {
		return &InputError{"These questions were updated after you opened them, so your answers were not recorded. Open the assessment again from your path."}
	}
	return nil
}

// SubmitAssessment scores an assessment and stores the attempt, its evidence and
// the recompiled path in one transaction.
//
// What is checked and decided here, not taken from the form: the skill, aspect
// and level come from the probe set; the profile comes from the goal; the key is
// never sent to the browser; and a repeat of a probe set already used is stored
// but does not count. Submitting the same form twice returns the first attempt.
// The path is rebuilt by the same deterministic planner as everywhere else.
func (s *Service) SubmitAssessment(ctx context.Context, goalID int64, in SubmitInput) (learning.Attempt, error) {
	if !validNonce(in.Nonce) {
		return learning.Attempt{}, &InputError{"This form is out of date. Open the assessment again from your path."}
	}
	set, ok := s.bank.Set(in.SetID)
	if !ok {
		return learning.Attempt{}, &InputError{"That assessment does not exist."}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return learning.Attempt{}, err
	}
	if prior, found, err := s.store.AttemptByNonce(ctx, g.ProfileID, in.Nonce); err != nil {
		return learning.Attempt{}, err
	} else if found {
		if prior.Goal != goalID || prior.ProbeSet != set.ID {
			return learning.Attempt{}, &InputError{"This form was already used for something else. Open the assessment again from your path."}
		}
		return prior, nil // the same submission arriving twice
	}
	if err := checkVersion(in.Version, set.Version); err != nil {
		return learning.Attempt{}, err
	}

	name, err := s.openCheck(ctx, goalID, set.Skill, set.Aspect, set.Level, in.StepID)
	if err != nil {
		return learning.Attempt{}, err
	}

	res, err := assess.Score(set, in.Answers)
	switch {
	case errors.Is(err, assess.ErrUnanswered):
		return learning.Attempt{}, ErrIncomplete
	case err != nil:
		return learning.Attempt{}, &InputError{"Some answers do not belong to this assessment. Open it again from your path."}
	}
	outcome, err := learning.ScoreKeyed(res.Correct, res.Total)
	if err != nil {
		return learning.Attempt{}, err
	}
	attempt := learning.Attempt{
		Profile: g.ProfileID, Goal: goalID, Skill: set.Skill, Name: name, Aspect: set.Aspect, Level: set.Level,
		ProbeSet: set.ID, Version: set.Version, Format: set.Format, Nonce: in.Nonce, Answers: res.Answers,
		Correct: res.Correct, Total: res.Total, Outcome: outcome, Method: learning.KeyedMethod,
	}
	note := fmt.Sprintf("Multiple choice, %d of %d correct, probe set %s v%d", res.Correct, res.Total, set.ID, set.Version)
	return s.persist(ctx, g, attempt, note)
}

// openCheck returns the name of the check on the goal's latest path that an
// assessment of this skill, aspect and level answers. A submission is accepted
// only for such a check, so a form cannot record a result for a level the path
// does not ask about (M7 review finding R4). stepID, when the form sends it, must
// name that check. The caller holds s.mu.
func (s *Service) openCheck(ctx context.Context, goalID int64, skill taxonomy.ID, aspect learning.Aspect, level learning.Level, stepID string) (string, error) {
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return "", err
	}
	want := "verify:" + string(skill) + ":" + string(aspect)
	step, found := learning.Step{}, false
	if have {
		step, found = latest.Plan.Step(want)
	}
	switch {
	case !found || step.Kind != learning.StepVerify || step.Target != level:
		return "", &InputError{"That assessment does not match a check on your current path. Open your path again and choose the check there."}
	case stepID != "" && stepID != want:
		return "", &InputError{"This form does not belong to that check. Open the assessment again from your path."}
	}
	return step.Name, nil
}

// persist stores one finished assessment: the attempt, the evidence it produces
// (none when the attempt could not be scored) and the recompiled path, in one
// transaction. The caller holds s.mu and has filled in everything about the
// attempt except what happens here: whether it counts, the time, the step and
// the path versions. A second submission with the same nonce returns the first.
func (s *Service) persist(ctx context.Context, g learning.Goal, attempt learning.Attempt, note string) (learning.Attempt, error) {
	if prior, found, err := s.store.AttemptByNonce(ctx, g.ProfileID, attempt.Nonce); err != nil {
		return learning.Attempt{}, err
	} else if found {
		return prior, nil
	}
	pin, err := s.inputs(ctx, g.ID)
	if err != nil {
		return learning.Attempt{}, err
	}
	scored := attempt.Outcome != learning.OutcomeUnscored
	attempt.Counted = scored && !learning.Fold(pin.log).State(attempt.Skill, attempt.Aspect).Attempted(attempt.ProbeSet)
	attempt.At = time.Now()

	var record *learning.Evidence
	if scored {
		kind, _ := attempt.Outcome.Kind()
		if !attempt.Counted {
			note += " (repeat: not counted)"
		}
		record = &learning.Evidence{
			Profile: g.ProfileID, Skill: attempt.Skill, Name: attempt.Name, Aspect: attempt.Aspect, Kind: kind, Level: attempt.Level,
			Ref: attempt.ProbeSet, Goal: g.ID, At: attempt.At, Note: note,
		}
	}

	var saves []store.PlanSave
	latest, have, err := s.store.LatestPlan(ctx, g.ID)
	if err != nil {
		return learning.Attempt{}, err
	}
	if have {
		attempt.SeqBefore = latest.Seq
		if step, found := latest.Plan.Step("verify:" + string(attempt.Skill) + ":" + string(attempt.Aspect)); found {
			attempt.StepID = step.ID
		}
		// Only a result changes the path: an attempt that could not be scored
		// leaves the path, and anything waiting to be recalculated, alone.
		if ok, _ := ready(pin.goal); ok && record != nil {
			done := completions(pin.log, g.ID)
			trigger := fmt.Sprintf("assessment: %s %s level %d, %s", attempt.Name, attempt.Aspect, int(attempt.Level), outcomeWord(attempt.Outcome))
			if saves, err = s.snapshotsFor(ctx, pin, latest, trigger, *record, done, done); err != nil {
				return learning.Attempt{}, err
			}
		}
	}

	// Finish the write even if the page is closed: it is all or nothing.
	saved, err := s.store.SaveAssessment(context.WithoutCancel(ctx), store.AssessmentSave{Attempt: attempt, Evidence: record, Plans: saves})
	if errors.Is(err, store.ErrDuplicateAttempt) {
		prior, found, lookup := s.store.AttemptByNonce(ctx, g.ProfileID, attempt.Nonce)
		if lookup != nil || !found {
			return learning.Attempt{}, errors.Join(err, lookup)
		}
		return prior, nil
	}
	return saved, err
}

func outcomeWord(o learning.Outcome) string {
	switch o {
	case learning.OutcomePass:
		return "passed"
	case learning.OutcomeMixed:
		return "inconclusive"
	case learning.OutcomeFail:
		return "not passed"
	case learning.OutcomeUnscored:
		return "not scored"
	default:
		return string(o)
	}
}

// EvidenceRow is an evidence record with a plain statement of where it came from.
type EvidenceRow struct {
	learning.Evidence
	Source    string
	Counted   bool
	Retracted bool
}

// StatusLine is the standing of one requirement aspect at one moment.
type StatusLine struct {
	Label  string
	Detail string
}

// OtherPath is another opportunity of the same profile whose path the new
// evidence has made out of date.
type OtherPath struct {
	Goal learning.Goal
}

// ResultView is the page shown after an assessment.
type ResultView struct {
	Attempt   learning.Attempt
	Goal      learning.Goal
	Profile   learning.Profile
	Statement assess.Statement
	Set       assess.ProbeSet
	Title     string // of the keyed or written set
	Review    []assess.Item
	Missing   string // why the questions cannot be shown again, when they cannot

	// Written assessments.
	Written    bool
	Prompt     string
	Code       string // code shown with a code-review question
	Answer     string
	Rubric     []CriterionRow
	Detail     learning.RubricDetail
	Failure    assess.Failure // when the answer could not be scored
	KeyedLinks []SetLink      // multiple-choice alternatives, never presented as equivalent

	Earlier []EvidenceRow // evidence for this skill and aspect from before this attempt
	Before  StatusLine
	After   StatusLine

	PathSaved     bool // a path exists for the goal
	Changed       bool // this attempt produced a new path version
	AlsoRecalced  bool // pending changes to other inputs were applied as a version of their own first
	Changes       []learning.Change
	MinutesBefore int
	MinutesAfter  int
	Seq           int
	Next          *learning.Step
	ChecksLeft    int
	PathNote      string // why the path was not updated, when it was not

	OtherSets   []SetLink // untaken sets for a genuine recheck
	CheckClosed bool      // the check is no longer on the latest path
	Others      []OtherPath
}

// SetLink is a link to another assessment of the same check.
type SetLink struct {
	ID      string
	Title   string
	Written bool
}

// CriterionRow is one rubric criterion beside what was judged for it.
type CriterionRow struct {
	ID            string
	Understanding string
	Required      bool
	Judged        bool
	Met           bool
	Quote         string
	Explanation   string
	Note          string
}

// Result assembles the page for one attempt of one goal.
func (s *Service) Result(ctx context.Context, goalID, attemptID int64) (ResultView, error) {
	a, err := s.store.Attempt(ctx, attemptID)
	if err != nil {
		return ResultView{}, err
	}
	if a.Goal != goalID {
		return ResultView{}, fmt.Errorf("attempt %d: %w", attemptID, store.ErrNotFound)
	}
	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return ResultView{}, err
	}
	log, err := s.store.Evidence(ctx, a.Profile)
	if err != nil {
		return ResultView{}, err
	}
	attempts, err := s.store.Attempts(ctx, a.Profile)
	if err != nil {
		return ResultView{}, err
	}

	profile, err := s.store.Profile(ctx, a.Profile)
	if err != nil {
		return ResultView{}, err
	}
	v := ResultView{Attempt: a, Goal: g, Profile: profile}
	if a.Format == learning.FormatRubric {
		s.describeWritten(&v)
	} else {
		s.describeKeyed(&v)
	}

	// Evidence for the same skill and aspect, with the assessment behind each record.
	byEvidence := map[int64]learning.Attempt{}
	for _, x := range attempts {
		if x.Evidence != 0 {
			byEvidence[x.Evidence] = x
		}
	}
	retracted := learning.RetractedIDs(log)
	var before, after []learning.Evidence
	for _, e := range log {
		// An unscored attempt wrote no evidence: it is placed by time, so that
		// records added later are not shown as its "before" (M7 review R8).
		unscoredBefore := a.Evidence == 0 && !e.At.After(a.At)
		if unscoredBefore || (a.Evidence != 0 && e.ID < a.Evidence) {
			before = append(before, e)
		}
		if unscoredBefore || (a.Evidence != 0 && e.ID <= a.Evidence) {
			after = append(after, e)
		}
		if a.Evidence != 0 && e.ID < a.Evidence && e.Skill == a.Skill && e.Aspect == a.Aspect && e.Kind != learning.Retraction {
			v.Earlier = append(v.Earlier, s.evidenceRow(e, byEvidence, retracted))
		}
	}
	v.Before, v.After = standing(before, a), standing(after, a)

	if err := s.describePath(ctx, &v); err != nil {
		return ResultView{}, err
	}

	// Another set is offered only while the check is still on the latest path.
	// After a failure the check has become learning, and the page says to do
	// that first (M7 review R3).
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return ResultView{}, err
	}
	if step, ok := latest.Plan.Step("verify:" + string(a.Skill) + ":" + string(a.Aspect)); !have || !ok || step.Target != a.Level {
		v.CheckClosed = true
	}
	taken := takenSets(attempts)
	for _, other := range s.bank.For(a.Skill, a.Aspect, a.Level) {
		if v.CheckClosed {
			break
		}
		if _, was := taken[other.ID]; !was {
			v.OtherSets = append(v.OtherSets, SetLink{ID: other.ID, Title: other.Title})
		}
	}
	for _, other := range s.bank.WrittenFor(a.Skill, a.Aspect, a.Level) {
		if _, was := taken[other.ID]; !was && s.eval != nil && !v.CheckClosed {
			v.OtherSets = append(v.OtherSets, SetLink{ID: other.ID, Title: other.Title + " (written, AI-assisted)", Written: true})
		}
	}
	if v.Others, err = s.outOfDate(ctx, a.Profile, goalID); err != nil {
		return ResultView{}, err
	}
	return v, nil
}

// describeKeyed fills in the questions and the statement of a multiple-choice attempt.
func (s *Service) describeKeyed(v *ResultView) {
	a := v.Attempt
	set, ok := s.bank.Set(a.ProbeSet)
	switch {
	case !ok || set.Version != a.Version:
		v.Missing = "The questions of this probe set have changed since you took it, so they cannot be shown again. The result and the evidence it produced are unchanged."
		set = assess.ProbeSet{ID: a.ProbeSet, Version: a.Version, Skill: a.Skill, Aspect: a.Aspect, Level: a.Level}
	default:
		answers := map[string]string{}
		for _, x := range a.Answers {
			answers[x.Question] = x.Option
		}
		if res, err := assess.Score(set, answers); err == nil {
			v.Review = res.Items
		} else {
			v.Missing = "The submitted answers cannot be matched to the questions any more."
		}
	}
	v.Set, v.Title = set, set.Title
	v.Statement = assess.Explain(set, a.Name, a.Correct, a.Outcome, a.Counted)
	if len(set.Questions) == 0 {
		v.Statement.Headline = fmt.Sprintf("%d of %d correct", a.Correct, a.Total)
		v.Statement.Limit = assess.Limitation(a.Aspect)
	}
}

// describeWritten fills in the rubric, the answer and what was judged for a
// written attempt, or says plainly that it could not be scored.
func (s *Service) describeWritten(v *ResultView) {
	a := v.Attempt
	v.Written, v.Answer = true, a.WrittenText()
	if err := json.Unmarshal([]byte(a.Detail), &v.Detail); err != nil {
		s.log.Warn("unreadable assessment detail", "attempt", a.ID, "error", err)
	}
	set, ok := s.bank.Written(a.ProbeSet)
	if !ok || set.Version != a.Version {
		v.Missing = "The rubric of this question has changed since you took it, so it cannot be shown again. The result and the evidence it produced are unchanged."
		set = assess.WrittenSet{ID: a.ProbeSet, Version: a.Version, Skill: a.Skill, Aspect: a.Aspect, Level: a.Level}
	}
	v.Title, v.Prompt, v.Code = set.Title, set.Prompt, set.Code
	judged := map[string]learning.CriterionResult{}
	for _, r := range v.Detail.Criteria {
		judged[r.ID] = r
	}
	for _, k := range set.Criteria {
		row := CriterionRow{ID: k.ID, Understanding: k.Understanding, Required: k.Required}
		if r, found := judged[k.ID]; found {
			row.Judged, row.Met, row.Quote, row.Explanation, row.Note = true, r.Met, r.Quote, r.Explanation, r.Note
		}
		v.Rubric = append(v.Rubric, row)
	}
	v.Statement = assess.ExplainWritten(set, a.Name, a.Correct, a.Total, a.Outcome, a.Counted, len(v.Detail.Flagged) > 0, v.Detail.Capped)
	if a.Outcome == learning.OutcomeUnscored {
		v.Failure = assess.FailureFor(a.Failure)
		for _, k := range s.bank.For(a.Skill, a.Aspect, a.Level) {
			v.KeyedLinks = append(v.KeyedLinks, SetLink{ID: k.ID, Title: k.Title})
		}
	}
}

// evidenceRow says in plain words where a record came from.
func (s *Service) evidenceRow(e learning.Evidence, attempts map[int64]learning.Attempt, retracted map[int64]bool) EvidenceRow {
	row := EvidenceRow{Evidence: e, Counted: true, Retracted: retracted[e.ID]}
	switch e.Kind {
	case learning.SelfReport:
		row.Source = "Your own claim"
	case learning.Completion:
		row.Source = "You marked the learning complete"
	case learning.Pass, learning.Fail, learning.Mixed:
		row.Source = "Assessment " + e.Ref
		if set, ok := s.bank.Set(e.Ref); ok {
			row.Source = "Assessment: " + set.Title
		} else if w, ok := s.bank.Written(e.Ref); ok {
			row.Source = "Written assessment (AI-assisted): " + w.Title
		}
		if a, ok := attempts[e.ID]; ok && !a.Counted {
			row.Counted = false
			row.Source += " (a repeat: recorded, not counted)"
		}
	case learning.Retraction:
		row.Source = "Retraction"
	}
	return row
}

// standing is where the attempt's skill aspect stood against the level it
// assessed, using only the evidence in log. Transfers are left out on purpose:
// this line is about the person's own evidence.
func standing(log []learning.Evidence, a learning.Attempt) StatusLine {
	state := learning.Fold(log).State(a.Skill, a.Aspect)
	v := learning.Assess(state, a.Level, true, learning.Credit{})
	return StatusLine{Label: fmt.Sprintf("Level %d needed: %s", int(a.Level), v.Status.Label()), Detail: v.Why}
}

// describePath fills in what happened to the goal's path.
func (s *Service) describePath(ctx context.Context, v *ResultView) error {
	a := v.Attempt
	if a.SeqBefore == 0 {
		v.PathNote = "This opportunity had no saved path when you took the assessment, so there was nothing to change. The result is kept as evidence and the path you compile next will use it."
		return nil
	}
	v.PathSaved = true
	before, err := s.store.Plan(ctx, v.Goal.ID, a.SeqBefore)
	if err != nil {
		return err
	}
	after, err := s.store.Plan(ctx, v.Goal.ID, a.SeqAfter)
	if err != nil {
		return err
	}
	v.Seq = a.SeqAfter
	v.MinutesBefore, v.MinutesAfter = before.Plan.TotalMinutes(), after.Plan.TotalMinutes()
	if a.SeqAfter > a.SeqBefore {
		v.Changed = true
		v.Changes = after.Changes
		v.AlsoRecalced = a.SeqAfter-a.SeqBefore > 1
	} else if ok, why := ready(v.Goal); !ok {
		v.PathNote = "The path was not recompiled. " + why
	}

	latest, _, err := s.store.LatestPlan(ctx, v.Goal.ID)
	if err != nil {
		return err
	}
	for _, step := range latest.Plan.Steps {
		switch {
		case step.Kind == learning.StepVerify:
			v.ChecksLeft++
		case v.Next == nil:
			next := step
			v.Next = &next
		}
	}
	return nil
}

// outOfDate lists the profile's other opportunities whose saved path no longer
// matches what the evidence now gives. They are marked, not rewritten: the
// developer recalculates each one, as for any other change.
func (s *Service) outOfDate(ctx context.Context, profileID, except int64) ([]OtherPath, error) {
	goals, err := s.store.Goals(ctx, profileID)
	if err != nil {
		return nil, err
	}
	var out []OtherPath
	for _, g := range goals {
		if g.ID == except {
			continue
		}
		latest, have, err := s.store.LatestPlan(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		in, err := s.inputs(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		if !have {
			continue
		}
		if ok, _ := ready(in.goal); !ok {
			continue
		}
		plan, _, err := s.compile(ctx, in)
		if err != nil {
			s.log.Warn("could not compare another path", "goal", g.ID, "error", err)
			continue
		}
		if plan.Hash() != latest.Hash {
			out = append(out, OtherPath{Goal: g})
		}
	}
	return out, nil
}
