package learning

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This file projects a path over the time before a deadline. It is a planning
// aid: it never changes the path, the evidence or any level, and it says nothing
// about whether someone is ready to do a job. It reads no clock; the caller
// supplies today's date.

// Errors for input that cannot be projected.
var (
	ErrBadDeadline     = errors.New("the deadline must be a date written YYYY-MM-DD")
	ErrDeadlineTooFar  = errors.New("the deadline is more than ten years away")
	ErrBadAvailability = errors.New("weekly learning time is out of range")
	ErrBadPolicy       = errors.New("the estimate range must satisfy 0 < low <= 100 <= high <= 300")
)

// MaxDeadlineYears bounds how far ahead a deadline may be, in calendar years
// (counted with AddDate, so leap days do not shorten it).
const MaxDeadlineYears = 10

// DateLayout is how a deadline is written.
const DateLayout = "2006-01-02"

// civil returns the calendar date of t at midnight UTC, so two dates can be
// subtracted without time zones or daylight saving getting in the way.
func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ParseDeadline reads a deadline date.
func ParseDeadline(s string) (time.Time, error) {
	t, err := time.Parse(DateLayout, s)
	if err != nil {
		return time.Time{}, ErrBadDeadline
	}
	return t, nil
}

// DeadlineState says where a deadline stands relative to today.
type DeadlineState string

// The states. Today and Expired leave no whole day of learning.
const (
	NoDeadline DeadlineState = "none"
	Expired    DeadlineState = "expired"
	DueToday   DeadlineState = "today"
	Open       DeadlineState = "open"
)

// Capacity is the learning time available before a deadline.
//
// Assumption: weekly time is spread evenly over the seven days of a week, so a
// day is one seventh of it. Days are whole calendar days from today up to, but
// not including, the deadline date, and minutes are rounded down so capacity is
// never overstated.
type Capacity struct {
	State         DeadlineState
	Deadline      string // the date, empty when none
	Days          int    // whole days left; 0 when the state is not Open
	WeeklyMinutes int
	Minutes       int
}

// CapacityFor works out the capacity. deadline is empty for none.
func CapacityFor(today time.Time, deadline string, weeklyMinutes int) (Capacity, error) {
	if weeklyMinutes < 0 || weeklyMinutes > MaxWeeklyMinutes {
		return Capacity{}, ErrBadAvailability
	}
	c := Capacity{State: NoDeadline, WeeklyMinutes: weeklyMinutes}
	if deadline == "" {
		return c, nil
	}
	end, err := ParseDeadline(deadline)
	if err != nil {
		return Capacity{}, err
	}
	days := int(civil(end).Sub(civil(today)).Hours() / 24)
	c.Deadline = deadline
	switch {
	case civil(end).After(civil(today).AddDate(MaxDeadlineYears, 0, 0)):
		return Capacity{}, ErrDeadlineTooFar
	case days < 0:
		c.State = Expired
	case days == 0:
		c.State = DueToday
	default:
		c.State, c.Days = Open, days
		c.Minutes = weeklyMinutes * days / 7
	}
	return c, nil
}

// Policy turns one baseline estimate into an illustrative range. It is a
// simple scaling of the learning estimates, not a statistical interval: the
// baseline itself is a rough table of minutes per level.
type Policy struct {
	LowPercent  int
	HighPercent int
}

// DefaultPolicy plans between three quarters of and one and a half times the
// baseline for learning. Checks are not scaled: a check takes about the same
// whatever happens.
var DefaultPolicy = Policy{LowPercent: 75, HighPercent: 150}

// Validate checks the policy.
func (p Policy) Validate() error {
	if p.LowPercent <= 0 || p.LowPercent > 100 || p.HighPercent < 100 || p.HighPercent > 300 {
		return ErrBadPolicy
	}
	return nil
}

// ParsePolicy reads "low,high" percentages, for example "75,150".
func ParsePolicy(s string) (Policy, error) {
	lo, hi, ok := strings.Cut(s, ",")
	if !ok {
		return Policy{}, fmt.Errorf("%w: want two percentages such as 75,150", ErrBadPolicy)
	}
	l, err1 := strconv.Atoi(strings.TrimSpace(lo))
	h, err2 := strconv.Atoi(strings.TrimSpace(hi))
	if err1 != nil || err2 != nil {
		return Policy{}, fmt.Errorf("%w: want two percentages such as 75,150", ErrBadPolicy)
	}
	p := Policy{LowPercent: l, HighPercent: h}
	return p, p.Validate()
}

// Estimate is minutes at the lower, baseline and upper planning estimate.
type Estimate struct{ Low, Base, High int }

func (e Estimate) add(o Estimate) Estimate {
	return Estimate{e.Low + o.Low, e.Base + o.Base, e.High + o.High}
}

// Feasibility is a cautious label for how mandatory work compares with time.
type Feasibility string

// The labels. None of them says someone is ready.
const (
	LabelNoDeadline Feasibility = "No deadline set"
	LabelFits       Feasibility = "Fits estimated learning budget"
	LabelMayFit     Feasibility = "May fit — estimation uncertainty remains"
	LabelExceeds    Feasibility = "Estimated preparation exceeds available capacity"
	LabelCannot     Feasibility = "Cannot estimate until unresolved requirements are addressed"
)

// Inputs are what a projection needs besides the path itself.
type Inputs struct {
	Plan     Plan
	Capacity Capacity
	Policy   Policy
	// NoAssessment says whether a verify step has no curated assessment. Nil
	// means every check can be taken.
	NoAssessment func(Step) bool
}

// ScheduleItem is one step in the order it would be worked on.
type ScheduleItem struct {
	Step       Step
	Minutes    int // baseline
	Cumulative int // baseline minutes up to and including this step
	Week       int // planning week it would end in, at the weekly time
	Fits       bool
	Reason     string // why it is not reached, when it is not
	// Partial is set when the item is one part of a learning step that is only
	// partly mandatory; Step then holds that part, and Levels the level ranges it
	// covers. The desirable part can be two ranges: below where mandatory work
	// starts and above where it ends.
	Partial bool
	Levels  []LevelRange
}

// LevelRange is a span of levels, From to To.
type LevelRange struct{ From, To Level }

// Projection is a path laid over the time available.
type Projection struct {
	Capacity Capacity
	Policy   Policy
	Label    Feasibility

	MandatoryLearn  Estimate
	RequiredChecks  Estimate
	Mandatory       Estimate // learning plus required checks
	DesirableLearn  Estimate
	DesirableChecks Estimate
	Desirable       Estimate
	Total           Estimate
	// Margin is capacity minus mandatory work: negative is a shortfall, positive
	// is spare time. Meaningful only when the deadline is not NoDeadline.
	Margin Estimate

	Schedule    []ScheduleItem // mandatory steps first, then desirable ones
	Outstanding []ScheduleItem // mandatory steps the capacity does not reach
	Deferred    []ScheduleItem // desirable steps the capacity does not reach
	Pending     []Decision     // unresolved alternatives
	Limits      []string       // what makes the projection incomplete
}

// Shortfall is the baseline mandatory work beyond the capacity, in minutes.
func (pr Projection) Shortfall() int {
	if pr.Capacity.State == NoDeadline {
		return 0
	}
	return max(0, pr.Mandatory.Base-pr.Capacity.Minutes)
}

func floor5(n int) int { return n / 5 * 5 }
func ceil5(n int) int  { return (n + 4) / 5 * 5 }

func (p Policy) estimate(s Step) Estimate {
	if s.Kind == StepVerify {
		return Estimate{s.Minutes, s.Minutes, s.Minutes}
	}
	return Estimate{
		Low:  floor5(s.Minutes * p.LowPercent / 100),
		Base: s.Minutes,
		High: ceil5(s.Minutes * p.HighPercent / 100),
	}
}

func (e Estimate) sub(o Estimate) Estimate {
	return Estimate{e.Low - o.Low, e.Base - o.Base, e.High - o.High}
}

// split divides a learning step that is only partly mandatory (Step.MustTarget)
// into its mandatory part, MustStart to MustTarget, and the desirable rest. The
// desirable part's estimate is the whole step's minus the mandatory part's, so
// the parts always add up to the step and nothing is counted twice.
func (p Policy) split(s Step) (must, nice ScheduleItem, mustEst, niceEst Estimate) {
	m, n := s, s
	m.From, m.Target, m.Minutes = s.MustStart(), s.MustTarget, s.MustMinutes
	n.Minutes, n.Must = s.Minutes-s.MustMinutes, false
	var rest []LevelRange
	if s.From < m.From {
		rest = append(rest, LevelRange{s.From, m.From})
	}
	if m.Target < s.Target {
		rest = append(rest, LevelRange{m.Target, s.Target})
	}
	if len(rest) > 0 { // always, for a step made by the planner
		n.From, n.Target = rest[0].From, rest[len(rest)-1].To
	}
	for _, part := range []*Step{&m, &n} {
		part.MustTarget, part.MustFrom, part.MustMinutes = 0, 0, 0
	}
	mustEst = p.estimate(m)
	return ScheduleItem{Step: m, Partial: true, Levels: []LevelRange{{m.From, m.Target}}},
		ScheduleItem{Step: n, Partial: true, Levels: rest},
		mustEst, p.estimate(s).sub(mustEst)
}

// Project lays a path over the time before a deadline.
//
// The whole path is kept: nothing is removed or hidden. Steps are listed with
// mandatory ones first (a mandatory step's prerequisites are mandatory too, so
// every prerequisite still comes first), then desirable ones in path order. A
// step that is mandatory only up to a lower level is listed twice: that part
// with the mandatory steps, the rest with the desirable ones. The schedule
// fills the capacity in that order and stops at the first step that does not
// fit, so no step is shown as reached while one it depends on is not. The
// baseline estimate is used for the schedule.
func Project(in Inputs) Projection {
	pol := in.Policy
	if pol.Validate() != nil {
		pol = DefaultPolicy
	}
	pr := Projection{Capacity: in.Capacity, Policy: pol, Pending: in.Plan.Pending}

	var mandatory, desirable []ScheduleItem
	for _, s := range in.Plan.Steps {
		est := pol.estimate(s)
		switch {
		case s.Must && s.Kind == StepVerify:
			pr.RequiredChecks = pr.RequiredChecks.add(est)
			mandatory = append(mandatory, ScheduleItem{Step: s})
		case s.Must && s.Kind == StepLearn && s.MustTarget > 0 && s.MustMinutes < s.Minutes:
			must, nice, mustEst, niceEst := pol.split(s)
			pr.MandatoryLearn = pr.MandatoryLearn.add(mustEst)
			pr.DesirableLearn = pr.DesirableLearn.add(niceEst)
			mandatory = append(mandatory, must)
			desirable = append(desirable, nice)
		case s.Must:
			pr.MandatoryLearn = pr.MandatoryLearn.add(est)
			mandatory = append(mandatory, ScheduleItem{Step: s})
		case s.Kind == StepVerify:
			pr.DesirableChecks = pr.DesirableChecks.add(est)
			desirable = append(desirable, ScheduleItem{Step: s})
		default:
			pr.DesirableLearn = pr.DesirableLearn.add(est)
			desirable = append(desirable, ScheduleItem{Step: s})
		}
	}
	pr.Mandatory = pr.MandatoryLearn.add(pr.RequiredChecks)
	pr.Desirable = pr.DesirableLearn.add(pr.DesirableChecks)
	pr.Total = pr.Mandatory.add(pr.Desirable)
	c := in.Capacity
	pr.Margin = Estimate{c.Minutes - pr.Mandatory.Low, c.Minutes - pr.Mandatory.Base, c.Minutes - pr.Mandatory.High}

	pr.Limits = limits(in, mandatory)
	pr.Label = label(pr, len(pr.Limits) > 0 && hasUnsupportedCheck(in, mandatory))
	pr.schedule(append(slices.Clone(mandatory), desirable...))
	return pr
}

func (in Inputs) unassessable(s Step) bool { return in.NoAssessment != nil && in.NoAssessment(s) }

func hasUnsupportedCheck(in Inputs, mandatory []ScheduleItem) bool {
	return slices.ContainsFunc(mandatory, func(it ScheduleItem) bool { return it.Step.Kind == StepVerify && in.unassessable(it.Step) })
}

func limits(in Inputs, mandatory []ScheduleItem) []string {
	var out []string
	if n := len(in.Plan.Pending); n > 0 {
		var names []string
		for _, d := range in.Plan.Pending {
			names = append(names, strings.Join(d.Names, " or "))
		}
		out = append(out, fmt.Sprintf("%d group(s) of alternatives are still undecided (%s). Work for them is not in these numbers.", n, strings.Join(names, "; ")))
	}
	var open []string
	for _, it := range mandatory {
		if s := it.Step; s.Kind == StepVerify && in.unassessable(s) {
			open = append(open, fmt.Sprintf("%s (%s)", s.Name, s.Aspect))
		}
	}
	if len(open) > 0 {
		out = append(out, fmt.Sprintf("No assessment that can still count is available for %d required check(s): %s. None exists for that level, or each one has been taken already. Their time is counted, but they cannot be closed in this tool.", len(open), strings.Join(open, ", ")))
	}
	return out
}

func label(pr Projection, unsupportedChecks bool) Feasibility {
	c := pr.Capacity
	switch {
	case len(pr.Pending) > 0:
		return LabelCannot
	case c.State == NoDeadline:
		return LabelNoDeadline
	}
	var l Feasibility
	switch m := pr.Mandatory; {
	case m.High <= c.Minutes:
		l = LabelFits
	case m.Base <= c.Minutes:
		l = LabelMayFit // the baseline fits, the upper estimate does not
	default:
		l = LabelExceeds
	}
	if l == LabelFits && unsupportedChecks {
		l = LabelMayFit // part of the work cannot be completed here: never a plain "fits"
	}
	return l
}

func (pr *Projection) schedule(items []ScheduleItem) {
	pending := map[string]bool{} // steps that are not reached
	cum, closed := 0, false
	weekly := pr.Capacity.WeeklyMinutes
	for _, item := range items {
		s := item.Step
		item.Minutes = s.Minutes
		cum += s.Minutes
		item.Cumulative = cum
		if weekly > 0 {
			item.Week = (cum + weekly - 1) / weekly
		}
		switch {
		case pr.Capacity.State == NoDeadline:
			item.Fits = !closed // no limit: everything is reachable, in order
		case !closed && cum <= pr.Capacity.Minutes:
			item.Fits = true
		default:
			closed = true
			item.Reason = notReached(s, pending, cum, pr.Capacity.Minutes)
		}
		if !item.Fits {
			pending[s.ID] = true
		}
		pr.Schedule = append(pr.Schedule, item)
		switch {
		case item.Fits:
		case s.Must:
			pr.Outstanding = append(pr.Outstanding, item)
		default:
			pr.Deferred = append(pr.Deferred, item)
		}
	}
}

func notReached(s Step, skipped map[string]bool, cum, capacity int) string {
	var waits []string
	for _, p := range s.Prereqs {
		if p.StepID != "" && skipped[p.StepID] {
			waits = append(waits, fmt.Sprintf("%s at level %d", p.Name, int(p.Level)))
		}
	}
	switch {
	case len(waits) > 0:
		return "Waits for a prerequisite that is not reached: " + strings.Join(waits, ", ") + "."
	case len(skipped) == 0:
		return fmt.Sprintf("Needs %d min in total up to this step, but %d min of capacity are available.", cum, capacity)
	default:
		return "Comes after a step that is not reached, so the time before it is already used up."
	}
}

// Unblocking is what would have to change for a target estimate to fit. Each
// calculation is a statement about arithmetic, not a promise that the developer
// can change anything.
type Unblocking struct {
	Target string // "baseline" or "upper"
	Need   int    // minutes of mandatory work

	MoreTime      bool // extra weekly time can be computed
	WeeklyMinutes int  // the weekly time that would cover Need
	ExtraWeekly   int  // minutes more per week than now
	MoreTimeWhy   string

	Extend      bool   // a later deadline can be computed
	ExtraDays   int    // days beyond the days that remain now
	TotalDays   int    // days from today to the new deadline
	NewDeadline string // the date those days lead to
	ExtendWhy   string
}

// WeeklyRounding is the step, in minutes, to which extra weekly time is rounded up.
const WeeklyRounding = 30

// Unblock works out the two availability changes for covering need minutes.
// Both round up, so the answer is never short of what is needed.
func Unblock(today time.Time, c Capacity, need int, target string) Unblocking {
	u := Unblocking{Target: target, Need: need}

	switch {
	case need <= c.Minutes:
		u.MoreTimeWhy, u.ExtendWhy = "The current time already covers this estimate.", "The current deadline already covers this estimate."
		return u
	case c.State != Open:
		u.MoreTimeWhy = "No whole day remains before the deadline, so no weekly time can cover it. Move the deadline instead."
	default:
		raw := (need*7 + c.Days - 1) / c.Days // smallest weekly minutes with floor(w*days/7) >= need
		w := (raw + WeeklyRounding - 1) / WeeklyRounding * WeeklyRounding
		if w > MaxWeeklyMinutes {
			u.MoreTimeWhy = fmt.Sprintf("It would take about %.1f hours a week, more than the %d hours a week this tool accepts.", float64(w)/60, MaxWeeklyMinutes/60)
		} else {
			u.MoreTime, u.WeeklyMinutes, u.ExtraWeekly = true, w, w-c.WeeklyMinutes
		}
	}

	if c.WeeklyMinutes == 0 {
		u.ExtendWhy = "Weekly learning time is zero, so no deadline would be enough. Add weekly time first."
		return u
	}
	total := (need*7 + c.WeeklyMinutes - 1) / c.WeeklyMinutes // smallest days with floor(weekly*days/7) >= need
	if civil(today).AddDate(0, 0, total).After(civil(today).AddDate(MaxDeadlineYears, 0, 0)) {
		u.ExtendWhy = "At this weekly time it would take more than ten years."
		return u
	}
	u.Extend, u.ExtraDays, u.TotalDays = true, total-c.Days, total
	u.NewDeadline = civil(today).AddDate(0, 0, total).Format(DateLayout)
	return u
}
