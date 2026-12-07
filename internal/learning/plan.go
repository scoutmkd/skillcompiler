package learning

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// PlanGraph is what the planner needs from the taxonomy.
type PlanGraph interface {
	Graph
	Lookup(taxonomy.ID) (taxonomy.Skill, bool)
	Prerequisites(taxonomy.ID) []taxonomy.Prerequisite
	Activity(skill taxonomy.ID, aspect string, level int) (taxonomy.Activity, bool)
}

// Errors the planner reports instead of producing a path it cannot trust.
var (
	ErrPrerequisiteCycle = errors.New("prerequisites depend on each other in a loop")
	ErrInvalidGraph      = errors.New("invalid prerequisite relationship")
)

// StepKind says what a step asks of the developer.
type StepKind string

// The kinds. A verify step is closed only by an assessment, never by marking it
// done, and it blocks nothing.
const (
	StepLearn  StepKind = "learn"
	StepVerify StepKind = "verify"
)

// Reason says why a step is on the path. Code is stable; Text is built from a
// template and the facts, never by a model.
type Reason struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// Prereq is a prerequisite of a step and how it stands.
type Prereq struct {
	Name   string `json:"name"`
	Level  Level  `json:"level"`
	State  string `json:"state"`             // how the developer's profile covers it, in words
	StepID string `json:"step_id,omitempty"` // set when it needs learning first
	Why    string `json:"why"`
}

// Step is one item of a learning path. Its ID is stable: the same skill, aspect
// and kind keep the same ID when the target or estimate changes, so a later path
// can say "changed" instead of "removed and added".
type Step struct {
	ID      string      `json:"id"`
	Kind    StepKind    `json:"kind"`
	Skill   taxonomy.ID `json:"skill"`
	Name    string      `json:"name"`
	Aspect  Aspect      `json:"aspect"`
	From    Level       `json:"from"`
	Target  Level       `json:"target"`
	Minutes int         `json:"minutes"` // an estimate
	Must    bool        `json:"must"`
	// MustTarget is set when only part of a mandatory step is mandatory: required
	// work needs this level, and a nice-to-have requirement asks for the higher
	// Target. MustFrom is set when required work also starts higher than From,
	// because the nice-to-have requirement's evidence puts the start lower (audit
	// finding G-01a); MustStart reads it. MustMinutes is the estimate from
	// MustStart to MustTarget. All are zero when the whole step has one priority,
	// so older snapshots read the same.
	MustTarget  Level    `json:"must_target,omitempty"`
	MustFrom    Level    `json:"must_from,omitempty"`
	MustMinutes int      `json:"must_minutes,omitempty"`
	Reason      Reason   `json:"reason"`
	Prereqs     []Prereq `json:"prereqs,omitempty"`
	ServesReqs  []string `json:"serves,omitempty"` // requirements this step is for, sorted
	Activity    string   `json:"activity,omitempty"`
	Outcome     string   `json:"outcome,omitempty"`
	Show        string   `json:"demonstrate,omitempty"` // a suggested way to show completion
	Curated     bool     `json:"curated"`               // false: built from a template
}

// MustStart is where the mandatory part of a step starts: MustFrom when it is
// set, else From.
func (s Step) MustStart() Level { return max(s.From, s.MustFrom) }

// Needs lists the IDs of the steps that must come first.
func (s Step) Needs() []string {
	var ids []string
	for _, p := range s.Prereqs {
		if p.StepID != "" {
			ids = append(ids, p.StepID)
		}
	}
	return ids
}

// Decision is something the planner cannot decide for the developer.
type Decision struct {
	Group int      `json:"group"`
	Names []string `json:"names"`
	Text  string   `json:"text"`
}

// Plan is an ordered path: verification steps first, then learning steps in an
// order that respects prerequisites.
type Plan struct {
	Steps   []Step     `json:"steps"`
	Pending []Decision `json:"pending,omitempty"`
}

// LearnMinutes is the estimated time of all learning steps.
func (p Plan) LearnMinutes() int {
	total := 0
	for _, s := range p.Steps {
		if s.Kind == StepLearn {
			total += s.Minutes
		}
	}
	return total
}

// Step returns a step by ID.
func (p Plan) Step(id string) (Step, bool) {
	for _, s := range p.Steps {
		if s.ID == id {
			return s, true
		}
	}
	return Step{}, false
}

// Blockers lists the prerequisites of a step that are learning steps still on
// this plan. A learning step with blockers cannot be marked done yet. A check
// never blocks: it is closed only by an assessment.
func (p Plan) Blockers(id string) []Prereq {
	s, ok := p.Step(id)
	if !ok {
		return nil
	}
	var out []Prereq
	for _, pre := range s.Prereqs {
		if dep, on := p.Step(pre.StepID); on && dep.Kind == StepLearn {
			out = append(out, pre)
		}
	}
	return out
}

// Hash identifies the content of a plan: equal inputs give equal hashes.
func (p Plan) Hash() string {
	raw, err := json.Marshal(p)
	if err != nil {
		return "" // unreachable: Plan holds only plain values
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Snapshot is a plan as it was compiled, kept unchanged. Completion is not part
// of it: it is derived from the evidence log.
type Snapshot struct {
	ID      int64
	GoalID  int64
	Seq     int
	At      time.Time
	Trigger string
	Hash    string
	Plan    Plan
	Changes []Change
}

// demand is a request that one skill aspect reach a level.
type demand struct {
	skill   taxonomy.ID
	name    string // the requirement's own name: a custom skill is not in the graph
	aspect  Aspect
	from    Level
	target  Level
	must    bool
	direct  string // the requirement that asked for it, empty for a prerequisite
	verdict Verdict
}

type builder struct {
	graph PlanGraph
	comp  Competency
	steps map[string]*Step
	// notes collects, per step, why prerequisites are on the path.
	prereqOf map[string][]string
	direct   map[string]Verdict
	// mustTarget is, per step, the highest level that mandatory work asks for,
	// and mustFrom the lowest level it starts from. Each is taken over mandatory
	// requests only, so a nice-to-have one cannot move them.
	mustTarget map[string]Level
	mustFrom   map[string]Level
	// checks holds, per check, every request for it in arrival order; they are
	// merged once all are known.
	checks map[string][]Step
}

// BuildPlan compiles an analysis into a path.
//
// Every confirmed requirement on an active route contributes steps. Hard
// prerequisites come from the overlay only; a parent in the supplied hierarchy
// is never a prerequisite. A step needed twice appears once, with the highest
// target. The same input always gives the same plan, whatever order it arrives in.
func BuildPlan(an Analysis, comp Competency, g PlanGraph) (Plan, error) {
	b := &builder{graph: g, comp: comp, steps: map[string]*Step{}, prereqOf: map[string][]string{}, direct: map[string]Verdict{},
		mustTarget: map[string]Level{}, mustFrom: map[string]Level{}, checks: map[string][]Step{}}

	// Walk requirements in a fixed order, so merged steps are built the same way.
	reqs := slices.Clone(an.Reqs)
	slices.SortFunc(reqs, func(a, c ReqGap) int {
		return cmp.Or(strings.Compare(string(a.Req.Skill), string(c.Req.Skill)))
	})
	for _, gap := range reqs {
		if (gap.Role != RoleRequired && gap.Role != RoleDesirable) || !gap.Route.OnPath() {
			continue
		}
		for _, a := range gap.Aspects {
			switch a.Verdict.Action {
			case ActionVerify:
				b.addVerify(gap, a)
			case ActionLearn:
				d := demand{skill: gap.Req.Skill, name: gap.Req.Name, aspect: a.Aspect, from: a.Verdict.From, target: a.Target,
					must: gap.Must, direct: gap.Req.Name, verdict: a.Verdict}
				if err := b.demand(d, nil); err != nil {
					return Plan{}, err
				}
			case ActionNone:
				// supported, or accepted for a nice-to-have: no step
			}
		}
	}

	for id, requests := range b.checks {
		check := mergeChecks(requests)
		b.steps[id] = &check
	}
	var plan Plan
	for _, s := range b.steps {
		b.finish(s)
		plan.Steps = append(plan.Steps, *s)
	}
	ordered, err := order(plan.Steps)
	if err != nil {
		return Plan{}, err
	}
	plan.Steps = ordered

	for _, grp := range an.Groups {
		if grp.Route == RoutePending {
			plan.Pending = append(plan.Pending, Decision{Group: grp.Number, Names: grp.Names, Text: grp.Note})
		}
	}
	return plan, nil
}

func stepID(kind StepKind, skill taxonomy.ID, aspect Aspect) string {
	return fmt.Sprintf("%s:%s:%s", kind, skill, aspect)
}

func (b *builder) addVerify(gap ReqGap, a AspectGap) {
	b.verify(&Step{
		ID: stepID(StepVerify, gap.Req.Skill, a.Aspect), Kind: StepVerify, Skill: gap.Req.Skill, Name: gap.Req.Name, Aspect: a.Aspect,
		Target: a.Target, Minutes: VerifyMinutes, Must: gap.Must,
		Reason:     Reason{Code: "VERIFY_" + a.Verdict.Code, Text: a.Verdict.Why + " This step is a check, not learning: it cannot be marked done."},
		ServesReqs: []string{gap.Req.Name},
	})
}

// verify records a request for a check. Requests for the same skill and aspect
// become one step, in mergeChecks.
func (b *builder) verify(s *Step) {
	b.checks[s.ID] = append(b.checks[s.ID], *s)
}

// mergeChecks makes one check of the requests for it, in arrival order.
//
// A check that mandatory work needs keeps the level that work asks for (audit
// finding G-01b). A nice-to-have request for a higher level is left out: the
// check cannot be closed at the lower level by an assessment for the higher
// one, and the higher level's assessments may all be used up, which must not
// make the mandatory check impossible. Once the mandatory level is settled, the
// path is compiled again and asks for the higher check then. Without a
// mandatory request, or below its level, the higher target wins as before; the
// step is mandatory if any request is, and a requirement's own reason is kept
// over a prerequisite's.
func mergeChecks(requests []Step) Step {
	var mustLevel Level
	for _, r := range requests {
		if r.Must {
			mustLevel = max(mustLevel, r.Target)
		}
	}
	var have *Step
	var later Level // the highest nice-to-have level left for later
	for _, s := range requests {
		if mustLevel > 0 && !s.Must && s.Target > mustLevel {
			later = max(later, s.Target)
			continue
		}
		if have == nil {
			have = &s
			continue
		}
		have.Target = max(have.Target, s.Target)
		have.Must = have.Must || s.Must
		for _, r := range s.ServesReqs {
			if !slices.Contains(have.ServesReqs, r) {
				have.ServesReqs = append(have.ServesReqs, r)
			}
		}
		if len(have.ServesReqs) == 0 || (len(s.ServesReqs) > 0 && strings.HasPrefix(have.Reason.Code, "VERIFY_PREREQ_")) {
			have.Reason = s.Reason
		}
	}
	slices.Sort(have.ServesReqs)
	if later > 0 {
		have.Reason.Text += fmt.Sprintf(" A nice-to-have requirement asks for level %d; that check comes once level %d is settled.", later, have.Target)
	}
	return *have
}

// demand merges a request into the step for its skill and aspect and expands
// the hard prerequisites it brings. stack holds the skills being expanded, to
// catch loops.
func (b *builder) demand(d demand, stack []taxonomy.ID) error {
	if slices.Contains(stack, d.skill) {
		return fmt.Errorf("%w: %s", ErrPrerequisiteCycle, b.chain(append(stack, d.skill)))
	}
	// A skill the developer asked for may be custom, so it is not in the graph.
	// One that only a prerequisite edge names must be there.
	name := d.name
	if skill, ok := b.graph.Lookup(d.skill); ok {
		name = cmp.Or(name, skill.Name)
	} else if name == "" {
		return fmt.Errorf("%w: unknown skill %s", ErrInvalidGraph, d.skill)
	}
	if d.from >= d.target {
		return nil // nothing left to learn: never plan an empty step
	}

	id := stepID(StepLearn, d.skill, d.aspect)
	step := b.steps[id]
	if step == nil {
		step = &Step{ID: id, Kind: StepLearn, Skill: d.skill, Name: name, Aspect: d.aspect, From: d.from, Target: d.target}
		b.steps[id] = step
	}
	step.From = min(step.From, d.from)
	step.Target = max(step.Target, d.target)
	step.Must = step.Must || d.must
	if d.must {
		b.mustTarget[id] = max(b.mustTarget[id], d.target)
		if from, seen := b.mustFrom[id]; !seen || d.from < from {
			b.mustFrom[id] = d.from
		}
	}
	if d.direct != "" {
		if !slices.Contains(step.ServesReqs, d.direct) {
			step.ServesReqs = append(step.ServesReqs, d.direct)
		}
		b.direct[id] = d.verdict
	}

	next := append(slices.Clone(stack), d.skill)
	for _, p := range b.graph.Prerequisites(d.skill) {
		req, ok := b.graph.Lookup(p.Requires)
		if !ok || p.Level < 1 || p.Level > 3 {
			return fmt.Errorf("%w: %s requires %s at level %d", ErrInvalidGraph, d.skill, p.Requires, p.Level)
		}
		need := Level(p.Level)
		v := Assess(b.comp.State(p.Requires, d.aspect), need, false, transferCredit(b.comp, b.graph, p.Requires, d.aspect, need))
		note := Prereq{Name: req.Name, Level: need, Why: p.Why}
		switch v.Action {
		case ActionNone:
			// Supported, or claimed or completed: a claim is accepted as a planning
			// assumption here, and its label says it is not assessed.
			note.State = prereqState(v.Status)
			step.addPrereq(note)
			continue
		case ActionVerify:
			// Conflicting, failed and since re-learnt, or inconclusive: never
			// treated as satisfied. A check for the prerequisite comes first.
			note.State = prereqState(v.Status) + ": a check comes first"
			note.StepID = stepID(StepVerify, p.Requires, d.aspect)
			step.addPrereq(note)
			b.verify(&Step{
				ID: note.StepID, Kind: StepVerify, Skill: p.Requires, Name: req.Name, Aspect: d.aspect,
				Target: need, Minutes: VerifyMinutes, Must: d.must,
				Reason: Reason{Code: "VERIFY_PREREQ_" + v.Code, Text: fmt.Sprintf("%s at level %d is a prerequisite of %s. %s This step is a check, not learning: it cannot be marked done.", req.Name, need, name, v.Why)},
			})
			continue
		case ActionLearn:
		}
		note.State = "needs learning first"
		note.StepID = stepID(StepLearn, p.Requires, d.aspect)
		step.addPrereq(note)
		b.prereqOf[note.StepID] = append(b.prereqOf[note.StepID], name)
		sub := demand{skill: p.Requires, aspect: d.aspect, from: v.From, target: need, must: d.must}
		if err := b.demand(sub, next); err != nil {
			return err
		}
	}
	return nil
}

func (s *Step) addPrereq(p Prereq) {
	for i, have := range s.Prereqs {
		if have.Name == p.Name {
			s.Prereqs[i].Level = max(have.Level, p.Level)
			return
		}
	}
	s.Prereqs = append(s.Prereqs, p)
}

var prereqStates = map[Status]string{
	StatusSupported:    "supported by assessment",
	StatusCompleted:    "learning completed, not assessed",
	StatusSelfReported: "self-reported, not assessed",
}

func prereqState(s Status) string {
	if text, ok := prereqStates[s]; ok {
		return text
	}
	return s.Label()
}

func (b *builder) chain(ids []taxonomy.ID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = string(id)
		if s, ok := b.graph.Lookup(id); ok {
			names[i] = s.Name
		}
	}
	return strings.Join(names, " > ")
}

// finish fills in the estimate, the reason and the activity once a step's
// target, start and prerequisites are final.
func (b *builder) finish(s *Step) {
	if s.Kind != StepLearn {
		return
	}
	slices.Sort(s.ServesReqs)
	slices.SortFunc(s.Prereqs, func(a, c Prereq) int { return strings.Compare(a.Name, c.Name) })
	s.Minutes = EffortMinutes(s.Aspect, s.From, s.Target, b.graph.EffortPercent(s.Skill))

	required := b.prereqOf[s.ID]
	slices.Sort(required)
	required = slices.Compact(required)

	var parts []string
	code := "PREREQUISITE"
	v, isDirect := b.direct[s.ID]
	if isDirect {
		code = v.Code
		parts = append(parts, v.Why, fmt.Sprintf("It serves: %s.", joinNames(s.ServesReqs)))
	} else {
		parts = append(parts, fmt.Sprintf("%s (%s) is a prerequisite for %s and is needed first.", s.Name, s.Aspect, joinNames(required)))
	}
	if isDirect && len(required) > 0 {
		parts = append(parts, fmt.Sprintf("It is also a prerequisite for %s, which comes later.", joinNames(required)))
	}
	// Only the part that mandatory work needs is mandatory, from where mandatory
	// work starts to where it ends (audit findings G-01 and G-01a).
	if mt, mf := b.mustTarget[s.ID], b.mustFrom[s.ID]; s.Must && (mt < s.Target || mf > s.From) {
		s.MustTarget = mt
		if mf > s.From {
			s.MustFrom = mf
		}
		s.MustMinutes = EffortMinutes(s.Aspect, s.MustStart(), mt, b.graph.EffortPercent(s.Skill))
		if mf > s.From {
			parts = append(parts, fmt.Sprintf("Required work goes from level %d to level %d. The rest of this step, between level %d and level %d, is for a nice-to-have requirement.", mf, mt, s.From, s.Target))
		} else {
			parts = append(parts, fmt.Sprintf("Required work needs level %d; the rest, to level %d, is nice to have.", mt, s.Target))
		}
	}
	s.Reason = Reason{Code: code, Text: strings.Join(parts, " ")}

	a, ok := b.graph.Activity(s.Skill, string(s.Aspect), int(s.Target))
	if ok {
		s.Activity, s.Outcome, s.Show, s.Curated = a.Activity, a.Outcome, a.Demonstrate, true
		return
	}
	s.Activity, s.Outcome, s.Show = genericActivity(s.Name, s.Aspect, s.Target)
}

// genericActivity is used where no curated activity exists. It is a concrete
// exercise with a visible result, not a link and not a claim about a resource.
func genericActivity(name string, aspect Aspect, level Level) (activity, outcome, show string) {
	switch aspect {
	case Concept:
		switch level {
		case LevelAware:
			activity = fmt.Sprintf("Read an overview of %s and write half a page in your own words: what problem it solves, its core ideas and one case where you would not use it.", name)
			outcome = fmt.Sprintf("You can say what %s is for and name its main ideas.", name)
		case LevelWorking:
			activity = fmt.Sprintf("Write an explanation of how %s works for a colleague: its main parts, how they interact and two common pitfalls. Check each statement against its official documentation.", name)
			outcome = fmt.Sprintf("You can explain how %s works and where it fits.", name)
		case LevelProficient, LevelNone:
			activity = fmt.Sprintf("Compare %s with a realistic alternative for one concrete scenario. Write a design note covering trade-offs, failure modes and limits.", name)
			outcome = fmt.Sprintf("You can weigh %s against alternatives and defend the choice.", name)
		}
	case Practice:
		switch level {
		case LevelAware:
			activity = fmt.Sprintf("Follow the official getting-started guide for %s end to end, then repeat the key steps from memory in a fresh project.", name)
			outcome = fmt.Sprintf("You can complete a guided task with %s.", name)
		case LevelWorking:
			activity = fmt.Sprintf("Build a small working project that uses %s for a realistic task, with tests or checks. Write down three decisions you made and why.", name)
			outcome = fmt.Sprintf("You can build and debug a small, realistic piece of work with %s on your own.", name)
		case LevelProficient, LevelNone:
			activity = fmt.Sprintf("Extend or maintain a non-trivial project that uses %s: handle errors, performance and deployment concerns, then write a short retrospective of what broke and how you fixed it.", name)
			outcome = fmt.Sprintf("You can design, maintain and troubleshoot non-trivial work with %s.", name)
		}
	}
	show = "Keep your notes or project as a record of what you did. A check can later confirm it."
	return activity, outcome, show
}

// order sorts steps topologically. Among steps that are ready, verification
// comes first (it can change the path), then required before nice-to-have, then
// concept before practice, then by name and ID. The choice never depends on the
// order the steps arrive in.
func order(steps []Step) ([]Step, error) {
	byID := make(map[string]Step, len(steps))
	waiting := make(map[string]int, len(steps)) // unmet prerequisites
	dependents := map[string][]string{}
	for _, s := range steps {
		byID[s.ID] = s
	}
	for _, s := range steps {
		for _, need := range s.Needs() {
			if _, ok := byID[need]; !ok {
				return nil, fmt.Errorf("%w: %s needs %s, which is not on the path", ErrInvalidGraph, s.ID, need)
			}
			waiting[s.ID]++
			dependents[need] = append(dependents[need], s.ID)
		}
	}

	// rank: 0 sorts first.
	rank := func(cond bool) int {
		if cond {
			return 0
		}
		return 1
	}
	less := func(a, c Step) int {
		return cmp.Or(
			cmp.Compare(rank(a.Kind == StepVerify), rank(c.Kind == StepVerify)),
			cmp.Compare(rank(a.Must), rank(c.Must)),
			cmp.Compare(rank(a.Aspect == Concept), rank(c.Aspect == Concept)),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(c.Name)),
			strings.Compare(a.ID, c.ID),
		)
	}

	var ready []Step
	for _, s := range steps {
		if waiting[s.ID] == 0 {
			ready = append(ready, s)
		}
	}
	out := make([]Step, 0, len(steps))
	for len(ready) > 0 {
		slices.SortFunc(ready, less)
		next := ready[0]
		ready = ready[1:]
		out = append(out, next)
		for _, dep := range dependents[next.ID] {
			if waiting[dep]--; waiting[dep] == 0 {
				ready = append(ready, byID[dep])
			}
		}
	}
	if len(out) != len(steps) {
		return nil, fmt.Errorf("%w among steps", ErrPrerequisiteCycle)
	}
	return out, nil
}

// joinNames writes "a", "a and b" or "a, b and c".
func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	default:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
}
