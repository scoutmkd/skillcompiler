package learning

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 12, 6, 15, 30, 0, 0, time.UTC) // the time of day must not matter

func TestCapacityArithmetic(t *testing.T) {
	for name, tc := range map[string]struct {
		deadline string
		weekly   int
		state    DeadlineState
		days     int
		minutes  int
	}{
		"none":              {"", 360, NoDeadline, 0, 0},
		"one full week":     {"2026-12-13", 360, Open, 7, 360},
		"three days":        {"2026-12-09", 360, Open, 3, 154}, // 360*3/7 = 154.28, rounded down
		"ten days":          {"2026-12-16", 420, Open, 10, 600},
		"tomorrow":          {"2026-12-07", 70, Open, 1, 10},
		"today":             {"2026-12-06", 360, DueToday, 0, 0},
		"yesterday":         {"2026-12-05", 360, Expired, 0, 0},
		"long ago":          {"2020-01-01", 360, Expired, 0, 0},
		"no weekly time":    {"2026-12-20", 0, Open, 14, 0},
		"leap day crossing": {"2028-03-01", 60, Open, 451, 60 * 451 / 7},
	} {
		c, err := CapacityFor(today, tc.deadline, tc.weekly)
		if err != nil || c.State != tc.state || c.Days != tc.days || c.Minutes != tc.minutes || c.WeeklyMinutes != tc.weekly {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}
}

func TestCapacityDoesNotDependOnTheTimeOfDay(t *testing.T) {
	a, _ := CapacityFor(time.Date(2026, 12, 6, 0, 0, 1, 0, time.UTC), "2026-12-13", 420)
	b, _ := CapacityFor(time.Date(2026, 12, 6, 23, 59, 59, 0, time.UTC), "2026-12-13", 420)
	local, _ := CapacityFor(time.Date(2026, 12, 6, 23, 0, 0, 0, time.FixedZone("x", 14*3600)), "2026-12-13", 420)
	if a != b || a != local {
		t.Errorf("%+v %+v %+v", a, b, local)
	}
}

func TestCapacityRejectsInvalidInput(t *testing.T) {
	for name, tc := range map[string]struct {
		deadline string
		weekly   int
		want     error
	}{
		"not a date":    {"next week", 60, ErrBadDeadline},
		"wrong layout":  {"06/12/2026", 60, ErrBadDeadline},
		"impossible":    {"2026-02-30", 60, ErrBadDeadline},
		"far away":      {"2060-01-01", 60, ErrDeadlineTooFar},
		"negative time": {"2026-12-20", -1, ErrBadAvailability},
		"huge time":     {"2026-12-20", MaxWeeklyMinutes + 1, ErrBadAvailability},
	} {
		if _, err := CapacityFor(today, tc.deadline, tc.weekly); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestPolicyRange(t *testing.T) {
	for _, p := range []Policy{{0, 150}, {101, 150}, {75, 99}, {75, 301}, {-5, 150}} {
		if p.Validate() == nil {
			t.Errorf("%+v accepted", p)
		}
	}
	if DefaultPolicy.Validate() != nil {
		t.Fatal("default policy invalid")
	}
	learn := Step{Kind: StepLearn, Minutes: 360}
	if e := DefaultPolicy.estimate(learn); e != (Estimate{270, 360, 540}) {
		t.Errorf("learn estimate = %+v", e)
	}
	// Rounded to five minutes, and never inverted, whatever the baseline.
	for m := 0; m <= 1000; m += 5 {
		for _, p := range []Policy{DefaultPolicy, {50, 200}, {100, 100}, {90, 110}} {
			e := p.estimate(Step{Kind: StepLearn, Minutes: m})
			if e.Low > e.Base || e.Base > e.High || e.Low%5 != 0 || e.High%5 != 0 {
				t.Fatalf("%+v at %d: %+v", p, m, e)
			}
		}
	}
	// A check is not scaled: it takes about as long whatever happens.
	if e := DefaultPolicy.estimate(Step{Kind: StepVerify, Minutes: VerifyMinutes}); e != (Estimate{20, 20, 20}) {
		t.Errorf("check estimate = %+v", e)
	}
	// An invalid policy falls back to the default rather than inventing numbers.
	pr := Project(Inputs{Plan: Plan{Steps: []Step{{ID: "learn:x:practice", Kind: StepLearn, Minutes: 100, Must: true}}}, Policy: Policy{}})
	if pr.Policy != DefaultPolicy {
		t.Errorf("policy = %+v", pr.Policy)
	}
}

func capacity(t *testing.T, deadline string, weekly int) Capacity {
	t.Helper()
	c, err := CapacityFor(today, deadline, weekly)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A mandatory FastAPI (which needs Python) and a desirable Pandas (which needs
// Python too): Python is shared and must be counted once, as mandatory.
func sharedPlan(t *testing.T) Plan {
	t.Helper()
	return compile(t, []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0),
		want(pandas, "Pandas", Nice, 0, 1, 0),
		want(sql, "SQL", Must, 0, 1, 0),
	}, Competency{}, fakePlanGraph(), nil)
}

func TestProjectSeparatesMandatoryDesirableAndChecks(t *testing.T) {
	plan := sharedPlan(t)
	// Add a required and a desirable check by hand: the planner makes them from evidence.
	plan.Steps = append([]Step{
		{ID: "verify:px:75:concept", Kind: StepVerify, Name: "Python", Aspect: Concept, Minutes: VerifyMinutes, Must: true},
		{ID: "verify:px:204:concept", Kind: StepVerify, Name: "Linux", Aspect: Concept, Minutes: VerifyMinutes},
	}, plan.Steps...)
	pr := Project(Inputs{Plan: plan, Capacity: capacity(t, "2026-12-27", 420)})

	var mustLearn, niceLearn int
	for _, s := range plan.Steps {
		switch {
		case s.Kind == StepLearn && s.Must:
			mustLearn += s.Minutes
		case s.Kind == StepLearn:
			niceLearn += s.Minutes
		}
	}
	if pr.MandatoryLearn.Base != mustLearn || pr.DesirableLearn.Base != niceLearn || mustLearn == 0 || niceLearn == 0 {
		t.Errorf("learning %d/%d vs %d/%d", pr.MandatoryLearn.Base, pr.DesirableLearn.Base, mustLearn, niceLearn)
	}
	if pr.RequiredChecks.Base != VerifyMinutes || pr.DesirableChecks.Base != VerifyMinutes {
		t.Errorf("checks %d / %d", pr.RequiredChecks.Base, pr.DesirableChecks.Base)
	}
	if pr.Mandatory.Base != mustLearn+VerifyMinutes || pr.Desirable.Base != niceLearn+VerifyMinutes || pr.Total.Base != pr.Mandatory.Base+pr.Desirable.Base {
		t.Errorf("totals %+v %+v %+v", pr.Mandatory, pr.Desirable, pr.Total)
	}
	// Shared prerequisite: Python is on the path once and is mandatory.
	python, ok := plan.Step("learn:px:75:practice")
	if !ok || !python.Must {
		t.Fatalf("python = %+v", python)
	}
	count := 0
	for _, it := range pr.Schedule {
		if it.Step.ID == python.ID {
			count++
		}
	}
	if count != 1 || len(pr.Schedule) != len(plan.Steps) {
		t.Errorf("python scheduled %d times, %d of %d steps scheduled", count, len(pr.Schedule), len(plan.Steps))
	}
	if want := capacity(t, "2026-12-27", 420).Minutes - pr.Mandatory.Base; pr.Margin.Base != want {
		t.Errorf("margin %d, want %d", pr.Margin.Base, want)
	}
}

func TestScheduleKeepsThePathAndRespectsPrerequisites(t *testing.T) {
	plan := sharedPlan(t)
	for _, deadline := range []string{"2026-12-07", "2026-12-13", "2026-12-20", "2027-02-01", "2026-12-01", ""} {
		pr := Project(Inputs{Plan: plan, Capacity: capacity(t, deadline, 300)})
		if len(pr.Schedule) != len(plan.Steps) {
			t.Fatalf("%s: a step was dropped: %d of %d", deadline, len(pr.Schedule), len(plan.Steps))
		}
		position := map[string]int{}
		reached := map[string]bool{}
		for i, it := range pr.Schedule {
			position[it.Step.ID] = i
			reached[it.Step.ID] = it.Fits
			if i > 0 && it.Cumulative < pr.Schedule[i-1].Cumulative {
				t.Errorf("%s: cumulative minutes go backwards", deadline)
			}
		}
		firstGap := -1
		for i, it := range pr.Schedule {
			for _, need := range it.Step.Needs() {
				if position[need] >= i {
					t.Errorf("%s: %s is scheduled before its prerequisite %s", deadline, it.Step.ID, need)
				}
				if it.Fits && !reached[need] {
					t.Errorf("%s: %s is reached but its prerequisite is not", deadline, it.Step.ID)
				}
			}
			if !it.Fits && firstGap < 0 {
				firstGap = i
			}
			if it.Fits && firstGap >= 0 {
				t.Errorf("%s: a step after the first gap is shown as reached", deadline)
			}
			if !it.Fits && deadline != "" && it.Reason == "" {
				t.Errorf("%s: %s is not reached and says nothing why", deadline, it.Step.ID)
			}
		}
		// Mandatory steps come before desirable ones.
		seenDesirable := false
		for _, it := range pr.Schedule {
			if !it.Step.Must {
				seenDesirable = true
			} else if seenDesirable {
				t.Errorf("%s: a mandatory step comes after a desirable one", deadline)
			}
		}
		if len(pr.Outstanding)+len(pr.Deferred) == 0 != (firstGap < 0) {
			t.Errorf("%s: outstanding and deferred lists disagree with the schedule", deadline)
		}
		for _, o := range pr.Outstanding {
			if !o.Step.Must {
				t.Errorf("%s: %s listed as outstanding mandatory work", deadline, o.Step.ID)
			}
		}
		for _, d := range pr.Deferred {
			if d.Step.Must {
				t.Errorf("%s: a mandatory step was deferred", deadline)
			}
		}
	}
}

func TestOptionalWorkIsDeferredBeforeMandatoryWorkIsTouched(t *testing.T) {
	plan := sharedPlan(t)
	probe := Project(Inputs{Plan: plan, Capacity: capacity(t, "2026-12-27", 300)})
	// Capacity for the mandatory work plus a little: desirable work must be deferred.
	weekly := (probe.Mandatory.Base + 30) * 7 / 21
	pr := Project(Inputs{Plan: plan, Capacity: capacity(t, "2026-12-27", weekly+7)})
	if len(pr.Outstanding) != 0 || len(pr.Deferred) == 0 {
		t.Fatalf("outstanding %d, deferred %d", len(pr.Outstanding), len(pr.Deferred))
	}
	if pr.Label != LabelFits && pr.Label != LabelMayFit {
		t.Errorf("label %q", pr.Label)
	}
}

// Ten years is counted in calendar years, so leap days cannot shorten it (R6).
func TestTenYearLimitCountsCalendarYears(t *testing.T) {
	day := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	if _, err := CapacityFor(day, "2036-12-06", 60); err != nil {
		t.Errorf("exactly ten years ahead was refused: %v", err)
	}
	if _, err := CapacityFor(day, "2036-12-07", 60); !errors.Is(err, ErrDeadlineTooFar) {
		t.Errorf("a day beyond ten years was accepted: %v", err)
	}
}

func TestFeasibilityLabels(t *testing.T) {
	plan := sharedPlan(t)
	base := Project(Inputs{Plan: plan, Capacity: capacity(t, "2027-06-01", 600)})
	m := base.Mandatory
	if m.Low >= m.Base || m.Base >= m.High {
		t.Fatalf("mandatory range %+v", m)
	}
	atMinutes := func(n int) Projection {
		// Build a capacity of exactly n minutes without relying on dates.
		return Project(Inputs{Plan: plan, Capacity: Capacity{State: Open, Days: 7, WeeklyMinutes: n, Minutes: n}})
	}
	for _, tc := range []struct {
		minutes int
		want    Feasibility
	}{
		{m.High, LabelFits}, {m.High + 500, LabelFits},
		// "May fit" needs the baseline to fit (DESIGN; M7 review finding R2): a
		// capacity that only the lower estimate fits is a shortfall.
		{m.High - 1, LabelMayFit}, {m.Base, LabelMayFit},
		{m.Base - 1, LabelExceeds}, {m.Low, LabelExceeds}, {0, LabelExceeds},
	} {
		if got := atMinutes(tc.minutes).Label; got != tc.want {
			t.Errorf("capacity %d: %q, want %q", tc.minutes, got, tc.want)
		}
	}
	// More time never makes the label worse.
	rank := map[Feasibility]int{LabelExceeds: 0, LabelMayFit: 1, LabelFits: 2}
	last := -1
	for n := 0; n <= m.High+100; n += 15 {
		r := rank[atMinutes(n).Label]
		if r < last {
			t.Fatalf("the label got worse at %d minutes", n)
		}
		last = r
	}
	// Nothing to do, whatever the time.
	empty := Project(Inputs{Plan: Plan{}, Capacity: capacity(t, "2026-12-05", 0)})
	if empty.Label != LabelFits || len(empty.Schedule) != 0 {
		t.Errorf("empty plan: %+v", empty)
	}
	if none := Project(Inputs{Plan: plan, Capacity: capacity(t, "", 300)}); none.Label != LabelNoDeadline || len(none.Schedule) != len(plan.Steps) {
		t.Errorf("no deadline: %q", none.Label)
	}
	for _, l := range []Feasibility{LabelFits, LabelMayFit, LabelExceeds, LabelCannot, LabelNoDeadline} {
		low := strings.ToLower(string(l))
		if strings.Contains(low, "ready") || strings.Contains(low, "guarantee") || strings.Contains(low, "%") {
			t.Errorf("label %q overclaims", l)
		}
	}
}

func TestUnresolvedAlternativesAndUnsupportedChecksAreNeverHidden(t *testing.T) {
	g := fakePlanGraph()
	// Java and Go need exactly the same work, so the group stays pending.
	plan := compile(t, []Requirement{
		want(java, "Java", Must, 0, 2, 1), want(golang, "Golang", Must, 0, 2, 1), want(sql, "SQL", Must, 0, 1, 0),
	}, Competency{}, g, nil)
	if len(plan.Pending) != 1 {
		t.Fatalf("pending = %+v", plan.Pending)
	}
	pr := Project(Inputs{Plan: plan, Capacity: capacity(t, "2027-06-01", 2000)})
	if pr.Label != LabelCannot || len(pr.Limits) == 0 || !strings.Contains(pr.Limits[0], "Golang or Java") {
		t.Errorf("label %q, limits %v", pr.Label, pr.Limits)
	}

	// A required check with no assessment: the plan may look as if it fits, but never plainly.
	checks := Plan{Steps: []Step{{ID: "verify:px:92:practice", Kind: StepVerify, Name: "SQL", Aspect: Practice, Minutes: VerifyMinutes, Must: true}}}
	in := Inputs{Plan: checks, Capacity: capacity(t, "2027-06-01", 600), NoAssessment: func(Step) bool { return true }}
	if pr := Project(in); pr.Label != LabelMayFit || len(pr.Limits) != 1 || !strings.Contains(pr.Limits[0], "SQL (practice)") {
		t.Errorf("label %q, limits %v", pr.Label, pr.Limits)
	}
	in.NoAssessment = nil
	if pr := Project(in); pr.Label != LabelFits || len(pr.Limits) != 0 {
		t.Errorf("supported check: %q %v", pr.Label, pr.Limits)
	}
}

func TestUnblockWeeklyTimeAndDeadline(t *testing.T) {
	for _, tc := range []struct {
		deadline string
		weekly   int
		need     int
	}{
		{"2026-12-27", 300, 2000}, {"2026-12-13", 60, 500}, {"2026-12-09", 120, 700}, {"2027-03-01", 30, 4000}, {"2026-12-07", 600, 200},
	} {
		c := capacity(t, tc.deadline, tc.weekly)
		u := Unblock(today, c, tc.need, "baseline")
		if !u.MoreTime || u.WeeklyMinutes%WeeklyRounding != 0 || u.ExtraWeekly != u.WeeklyMinutes-tc.weekly || u.ExtraWeekly <= 0 {
			t.Errorf("%+v: more time %+v", tc, u)
			continue
		}
		covered := capacity(t, tc.deadline, u.WeeklyMinutes)
		if covered.Minutes < tc.need {
			t.Errorf("%+v: %d weekly minutes give %d, need %d", tc, u.WeeklyMinutes, covered.Minutes, tc.need)
		}
		// Rounding is conservative, not wasteful: one rounding step less is too little.
		if less := capacity(t, tc.deadline, u.WeeklyMinutes-WeeklyRounding); less.Minutes >= tc.need {
			t.Errorf("%+v: %d weekly minutes would already do", tc, u.WeeklyMinutes-WeeklyRounding)
		}
		if !u.Extend || u.ExtraDays <= 0 || u.TotalDays != c.Days+u.ExtraDays {
			t.Errorf("%+v: extend %+v", tc, u)
			continue
		}
		later := capacity(t, u.NewDeadline, tc.weekly)
		if later.Minutes < tc.need || later.Days != u.TotalDays {
			t.Errorf("%+v: new deadline %s gives %d, need %d", tc, u.NewDeadline, later.Minutes, tc.need)
		}
		if one, _ := CapacityFor(today, civil(today).AddDate(0, 0, u.TotalDays-1).Format(DateLayout), tc.weekly); one.Minutes >= tc.need {
			t.Errorf("%+v: a day earlier would already do", tc)
		}
	}
}

func TestUnblockEdgeCases(t *testing.T) {
	// Already covered: nothing to compute.
	if u := Unblock(today, capacity(t, "2027-01-01", 600), 100, "baseline"); u.MoreTime || u.Extend || u.MoreTimeWhy == "" {
		t.Errorf("covered: %+v", u)
	}
	// Zero weekly time: more weekly time works, a later deadline cannot, and it says so.
	u := Unblock(today, capacity(t, "2026-12-20", 0), 300, "upper")
	if !u.MoreTime || u.Extend || !strings.Contains(u.ExtendWhy, "zero") {
		t.Errorf("zero weekly: %+v", u)
	}
	// Expired or due today: more weekly time cannot help, a new date can.
	for _, d := range []string{"2026-12-06", "2026-11-01"} {
		u := Unblock(today, capacity(t, d, 300), 600, "baseline")
		if u.MoreTime || u.MoreTimeWhy == "" || !u.Extend || u.ExtraDays != u.TotalDays || u.NewDeadline <= "2026-12-06" {
			t.Errorf("%s: %+v", d, u)
		}
	}
	// Needing more than the tool accepts is reported, not suggested.
	if u := Unblock(today, capacity(t, "2026-12-08", 60), 100000, "baseline"); u.MoreTime || !strings.Contains(u.MoreTimeWhy, "hours a week") {
		t.Errorf("absurd: %+v", u)
	}
	// Both impossible: explained, nothing invented.
	if u := Unblock(today, capacity(t, "2026-12-06", 0), 100, "baseline"); u.MoreTime || u.Extend || u.MoreTimeWhy == "" || u.ExtendWhy == "" {
		t.Errorf("both: %+v", u)
	}
}

func TestHypotheticalsUseThePlannerNotSubtraction(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{
		want(fastapi, "FastAPI", Must, 0, 2, 0), // needs Python 2
		want(pandas, "Pandas", Must, 0, 1, 0),   // needs Python 1
		want(sql, "SQL", Must, 0, 1, 0),
		want(docker, "Docker", Nice, 0, 1, 0),
	}
	before := slices.Clone(reqs)
	in := Inputs{Capacity: capacity(t, "2026-12-20", 200)}
	found, unchanged, err := Hypotheticals(reqs, Competency{}, g, nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reqs, before) {
		t.Fatal("the original requirements were changed")
	}
	if len(found)+len(unchanged) != 3 {
		t.Fatalf("units: %d found, %v unchanged", len(found), unchanged)
	}
	byName := map[string]Hypothetical{}
	for _, h := range found {
		byName[h.Unit.Name] = h
	}
	standalone := func(r Requirement) int {
		plan := compile(t, []Requirement{r}, Competency{}, g, nil)
		return plan.LearnMinutes()
	}
	// Relaxing Pandas removes only Pandas' own step: Python stays mandatory for FastAPI.
	if h, ok := byName["Pandas"]; !ok || h.Difference <= 0 || h.Difference >= standalone(reqs[1]) {
		t.Errorf("Pandas: %+v (standalone %d)", h.Difference, standalone(reqs[1]))
	}
	// Relaxing FastAPI removes less than its standalone cost: Python level 1 is still needed by Pandas.
	if h, ok := byName["FastAPI"]; !ok || h.Difference <= 0 || h.Difference >= standalone(reqs[0]) {
		t.Errorf("FastAPI: %+v (standalone %d)", h.Difference, standalone(reqs[0]))
	}
	for name, h := range byName {
		if h.Original.Mandatory.Base-h.Simulated.Mandatory.Base != h.Difference {
			t.Errorf("%s: difference %d does not match the projections", name, h.Difference)
		}
		if h.Shortfall != max(0, h.Simulated.Mandatory.Base-in.Capacity.Minutes) || h.FitsBase != (h.Shortfall == 0) {
			t.Errorf("%s: shortfall %d, fits %v", name, h.Shortfall, h.FitsBase)
		}
		if h.FitsUpper && !h.FitsBase {
			t.Errorf("%s: fits the upper estimate but not the baseline", name)
		}
	}
	for i := 1; i < len(found); i++ {
		if found[i].Difference > found[i-1].Difference {
			t.Error("results are not ordered by effort removed")
		}
	}
	if !slices.Contains(unchanged, "SQL") && byName["SQL"].Difference == 0 {
		t.Error("an unchanged unit must be listed as unchanged")
	}
}

func TestHypotheticalGroupsAreRelaxedTogether(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{
		want(java, "Java", Must, 0, 2, 1), want(golang, "Golang", Must, 0, 2, 1), want(sql, "SQL", Must, 0, 1, 0),
	}
	units := MandatoryUnits(reqs)
	var names []string
	for _, u := range units {
		names = append(names, u.Name)
	}
	if !slices.Equal(names, []string{"Golang or Java", "SQL"}) || !units[0].Group {
		t.Fatalf("units = %+v", units)
	}
	// One member alone would change nothing; the pair does.
	one := Relax(reqs, "req:"+string(java))
	if !slices.Equal(one, reqs) {
		t.Error("a grouped member must not be relaxed on its own")
	}
	both := Relax(reqs, units[0].Key)
	if both[0].Importance != Nice || both[1].Importance != Nice || both[2].Importance != Must || reqs[0].Importance != Must {
		t.Errorf("relaxed = %+v", both)
	}
	found, _, err := Hypotheticals(reqs, Competency{}, g, nil, Inputs{Capacity: capacity(t, "2026-12-20", 200)})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range found {
		if h.Unit.Name == "Golang or Java" && len(h.Simulated.Pending) == 0 {
			t.Error("a relaxed group that is still undecided must say its estimate is incomplete")
		}
	}
}

func TestCounterfactualsDoNotChangeEvidenceOrTheOriginalPath(t *testing.T) {
	g := fakePlanGraph()
	reqs := []Requirement{want(fastapi, "FastAPI", Must, 0, 2, 0), want(sql, "SQL", Must, 0, 2, 0)}
	comp := forProfile(on(python, Evidence{Kind: Completion, Level: 1}), on(sql, Evidence{Kind: SelfReport, Level: 2}))
	plan, _, err := PlanFor(reqs, comp, g, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash, state := plan.Hash(), comp.State(sql, Practice)
	for range 3 {
		if _, _, err := Hypotheticals(reqs, comp, g, nil, Inputs{Capacity: capacity(t, "2026-12-20", 120)}); err != nil {
			t.Fatal(err)
		}
	}
	again, _, _ := PlanFor(reqs, comp, g, nil)
	if again.Hash() != hash || !reflect.DeepEqual(comp.State(sql, Practice), state) || reqs[0].Importance != Must {
		t.Error("a simulation changed its inputs")
	}
}

func TestParsePolicy(t *testing.T) {
	if p, err := ParsePolicy(" 60 , 200 "); err != nil || p != (Policy{60, 200}) {
		t.Errorf("got %+v, %v", p, err)
	}
	for _, bad := range []string{"", "75", "a,b", "0,150", "150,75", "75,400", "75,150,1"} {
		if _, err := ParsePolicy(bad); !errors.Is(err, ErrBadPolicy) {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}
