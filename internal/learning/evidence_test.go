package learning

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// ev builds a record. IDs are assigned in the order records are listed.
func evidenceOf(records ...Evidence) []Evidence {
	for i := range records {
		records[i].ID = int64(i + 1)
		withRef(&records[i])
		if records[i].Skill == "" {
			records[i].Skill = "px:1"
		}
		if records[i].Aspect == "" {
			records[i].Aspect = Practice
		}
	}
	return records
}

// withRef gives a check a probe set of its own unless the test chose one, so
// that tests which do not care about repeats never produce one.
func withRef(e *Evidence) {
	if (e.Kind == Pass || e.Kind == Fail || e.Kind == Mixed) && e.Ref == "" {
		e.Ref = fmt.Sprintf("set-%d", e.ID)
	}
}

func claim(l Level) Evidence { return Evidence{Kind: SelfReport, Level: l} }
func pass(l Level) Evidence  { return Evidence{Kind: Pass, Level: l} }
func fail(l Level) Evidence  { return Evidence{Kind: Fail, Level: l} }
func mixed(l Level) Evidence { return Evidence{Kind: Mixed, Level: l} }
func done(l Level) Evidence  { return Evidence{Kind: Completion, Level: l} }

func stateOf(records []Evidence) AspectState { return Fold(records).State("px:1", Practice) }

// TestRulesFromTheDesign walks the "required tests" list in docs/DESIGN.md.
func TestRulesFromTheDesign(t *testing.T) {
	tests := []struct {
		name     string
		evidence []Evidence
		target   Level
		must     bool
		status   Status
		action   Action
		from     Level
	}{
		{"claim 3 then pass 1 supports only 1", evidenceOf(claim(3), pass(1)), 1, true, StatusSupported, ActionNone, 0},
		{"claim 3 then pass 1 does not validate 3", evidenceOf(claim(3), pass(1)), 3, true, StatusSelfReported, ActionVerify, 0},
		{"pass 2 then fail 1 conflicts and keeps the pass", evidenceOf(pass(2), fail(1)), 2, true, StatusConflicting, ActionVerify, 0},
		{"fail 3 leaves target 2 supported", evidenceOf(pass(2), fail(3)), 2, true, StatusSupported, ActionNone, 0},
		{"claim 3 then fail 2 adds a learn step from 1", evidenceOf(claim(3), fail(2)), 3, true, StatusGap, ActionLearn, 1},
		{"completion never raises supported", evidenceOf(done(3)), 3, true, StatusCompleted, ActionVerify, 0},
		{"completion of a nice-to-have needs no verification", evidenceOf(done(3)), 3, false, StatusCompleted, ActionNone, 0},
		{"completion then fail keeps work to do", evidenceOf(done(2), fail(2)), 2, true, StatusGap, ActionLearn, 1},
		{"fail then completion awaits re-check", evidenceOf(fail(2), done(2)), 2, true, StatusRecheck, ActionVerify, 0},
		{"a smaller completion after a fail is not enough", evidenceOf(fail(2), done(1)), 2, true, StatusGap, ActionLearn, 1},
		{"later pass resolves a failure", evidenceOf(fail(2), pass(2)), 2, true, StatusSupported, ActionNone, 0},
		{"a pass above a failure also resolves it", evidenceOf(fail(1), pass(2)), 2, true, StatusSupported, ActionNone, 0},
		{"mixed keeps earlier support", evidenceOf(pass(2), mixed(2)), 2, true, StatusSupported, ActionNone, 0},
		{"mixed with a claim asks for a new check", evidenceOf(claim(2), mixed(2)), 2, true, StatusInconclusive, ActionVerify, 0},
		{"mixed without a claim keeps learning", evidenceOf(claim(1), mixed(2)), 2, true, StatusInconclusive, ActionLearn, 1},
		{"a claim of 3 covers target 2 only as self-reported", evidenceOf(claim(3)), 2, true, StatusSelfReported, ActionVerify, 0},
		{"claim of a nice-to-have is accepted without a step", evidenceOf(claim(2)), 2, false, StatusSelfReported, ActionNone, 0},
		{"partial claim learns from the claim", evidenceOf(claim(1)), 3, true, StatusPartial, ActionLearn, 1},
		{"nothing known is missing", nil, 2, true, StatusMissing, ActionLearn, 0},
		{"a lower claim after a higher one replaces it", evidenceOf(claim(3), claim(1)), 3, true, StatusPartial, ActionLearn, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := Assess(stateOf(tt.evidence), tt.target, tt.must, Credit{})
			if v.Status != tt.status || v.Action != tt.action || v.From != tt.from {
				t.Errorf("got %s/%s from %d, want %s/%s from %d (%s)", v.Status, v.Action, v.From, tt.status, tt.action, tt.from, v.Why)
			}
			if v.Why == "" || v.Code == "" {
				t.Error("every verdict must explain itself")
			}
		})
	}
}

func TestSupportKeepsTheStrongestPassThroughLaterFailures(t *testing.T) {
	st := stateOf(evidenceOf(pass(2), fail(1), fail(2)))
	if st.Supported != 2 {
		t.Errorf("Supported = %d, a failure must not erase an earlier pass", st.Supported)
	}
	if got := st.OpenFails(); !slices.Equal(got, []Level{1, 2}) {
		t.Errorf("open failures = %v, the contradiction must stay visible", got)
	}
}

func TestConceptualEvidenceDoesNotEstablishPractice(t *testing.T) {
	records := evidenceOf(
		Evidence{Kind: Pass, Level: 3, Aspect: Concept},
		Evidence{Kind: SelfReport, Level: 3, Aspect: Concept},
		Evidence{Kind: Completion, Level: 3, Aspect: Concept},
	)
	comp := Fold(records)
	if v := Assess(comp.State("px:1", Concept), 3, true, Credit{}); v.Status != StatusSupported {
		t.Errorf("concept status = %s", v.Status)
	}
	practice := comp.State("px:1", Practice)
	if practice.BestKnown() != 0 || len(practice.OpenFails()) != 0 {
		t.Errorf("practice state = %+v, want none", practice)
	}
	if v := Assess(practice, 1, true, Credit{}); v.Status != StatusMissing {
		t.Errorf("practice status = %s, want missing", v.Status)
	}
}

func TestEvidenceStaysWithItsSkill(t *testing.T) {
	records := evidenceOf(
		Evidence{Kind: Pass, Level: 3, Skill: "px:2"},
		Evidence{Kind: SelfReport, Level: 2, Skill: "px:1"},
	)
	comp := Fold(records)
	if got := comp.State("px:1", Practice); got.Supported != 0 || got.Claimed != 2 {
		t.Errorf("px:1 = %+v", got)
	}
	if got := comp.State("px:2", Practice); got.Supported != 3 || got.Claimed != 0 {
		t.Errorf("px:2 = %+v", got)
	}
}

func TestSelfReportNeverTouchesAssessmentHistory(t *testing.T) {
	st := stateOf(evidenceOf(pass(2), fail(1), done(2), claim(0), claim(3), claim(1)))
	if st.Claimed != 1 {
		t.Errorf("Claimed = %d, want the latest report", st.Claimed)
	}
	if st.Supported != 2 || st.Completed != 2 || !slices.Equal(st.OpenFails(), []Level{1}) {
		t.Errorf("assessment history changed by a self-report: %+v", st)
	}
}

func TestRetractionCancelsOnlyItsTarget(t *testing.T) {
	records := evidenceOf(pass(3), done(2), claim(2))
	records = append(records, Evidence{ID: 10, Kind: Retraction, Retracts: 1, Skill: "px:1", Aspect: Practice})
	st := stateOf(records)
	if st.Supported != 0 || st.Completed != 2 || st.Claimed != 2 {
		t.Errorf("state = %+v, only the pass should be cancelled", st)
	}
	// The cancelled record is still in the input: nothing was deleted.
	if len(records) != 4 {
		t.Fatal("the log must keep every record")
	}
}

func TestRetractingAFailureReopensNothingElse(t *testing.T) {
	records := evidenceOf(pass(2), fail(1))
	records = append(records, Evidence{ID: 3, Kind: Retraction, Retracts: 2, Skill: "px:1", Aspect: Practice})
	if v := Assess(stateOf(records), 2, true, Credit{}); v.Status != StatusSupported {
		t.Errorf("status = %s, want supported once the failure is retracted", v.Status)
	}
}

func TestRepeatedProbeSetDoesNotCount(t *testing.T) {
	first := Evidence{Kind: Fail, Level: 2, Ref: "set-1"}
	again := Evidence{Kind: Pass, Level: 2, Ref: "set-1"}
	st := stateOf(evidenceOf(first, again))
	if st.Supported != 0 || st.Repeats != 1 {
		t.Errorf("Supported %d, Repeats %d: a repeat of an attempted probe set must not count", st.Supported, st.Repeats)
	}
	other := Evidence{Kind: Pass, Level: 2, Ref: "set-2"}
	if st := stateOf(evidenceOf(first, other)); st.Supported != 2 {
		t.Errorf("a different probe set must count, Supported = %d", st.Supported)
	}
}

func TestFoldIgnoresInputOrder(t *testing.T) {
	records := evidenceOf(claim(3), pass(1), fail(2), done(2), mixed(3), pass(2), claim(2), done(3), fail(3))
	want := stateOf(records)
	wantStatus := Assess(want, 3, true, Credit{})

	rng := rand.New(rand.NewPCG(1, 2))
	for range 50 {
		shuffled := slices.Clone(records)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		got := stateOf(shuffled)
		if got.Claimed != want.Claimed || got.Supported != want.Supported || got.Completed != want.Completed ||
			!slices.Equal(got.OpenFails(), want.OpenFails()) || Assess(got, 3, true, Credit{}) != wantStatus {
			t.Fatalf("order changed the result: %+v vs %+v", got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name string
		e    Evidence
		ok   bool
	}{
		{"claim none", Evidence{Skill: "px:1", Aspect: Concept, Kind: SelfReport, Level: 0}, true},
		{"pass 0", Evidence{Skill: "px:1", Aspect: Concept, Kind: Pass, Level: 0}, false},
		{"pass 4", Evidence{Skill: "px:1", Aspect: Concept, Kind: Pass, Level: 4}, false},
		{"bad aspect", Evidence{Skill: "px:1", Aspect: "both", Kind: Pass, Level: 1}, false},
		{"no skill", Evidence{Aspect: Concept, Kind: Pass, Level: 1}, false},
		{"unknown kind", Evidence{Skill: "px:1", Aspect: Concept, Kind: "guess", Level: 1}, false},
		{"pass without a probe set", Evidence{Skill: "px:1", Aspect: Concept, Kind: Pass, Level: 1}, false},
		{"fail with a probe set", Evidence{Skill: "px:1", Aspect: Concept, Kind: Fail, Level: 1, Ref: "set-1"}, true},
		{"retraction without target", Evidence{Skill: "px:1", Aspect: Concept, Kind: Retraction}, false},
		{"retraction", Evidence{Skill: "px:1", Aspect: Concept, Kind: Retraction, Retracts: 4}, true},
		{"long note", Evidence{Skill: "px:1", Aspect: Concept, Kind: Pass, Level: 1, Note: strings.Repeat("x", MaxNoteRunes+1)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.e.Validate()
			if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrInvalidEvidence)) {
				t.Errorf("Validate() = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}

func TestEffortMinutes(t *testing.T) {
	tests := []struct {
		aspect   Aspect
		from, to Level
		percent  int
		want     int
	}{
		{Practice, 0, 2, 100, 480},
		{Practice, 2, 2, 100, 0},
		{Practice, 3, 1, 100, 0},
		{Concept, 1, 3, 100, 360},
		{Practice, 0, 1, 150, 180},
		{Practice, 0, 1, 70, 85},
	}
	for _, tt := range tests {
		if got := EffortMinutes(tt.aspect, tt.from, tt.to, tt.percent); got != tt.want {
			t.Errorf("EffortMinutes(%s, %d, %d, %d) = %d, want %d", tt.aspect, tt.from, tt.to, tt.percent, got, tt.want)
		}
	}
}
