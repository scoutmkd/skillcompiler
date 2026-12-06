package learning

import (
	"errors"
	"testing"
)

func TestScoreKeyed(t *testing.T) {
	tests := []struct {
		correct, total int
		want           Outcome
		err            bool
	}{
		{3, 3, OutcomePass, false},
		{2, 3, OutcomeMixed, false},
		{1, 3, OutcomeFail, false},
		{0, 3, OutcomeFail, false},
		{4, 3, "", true},
		{-1, 3, "", true},
		{2, 2, "", true},
	}
	for _, tt := range tests {
		got, err := ScoreKeyed(tt.correct, tt.total)
		if (err != nil) != tt.err || got != tt.want || (err != nil && !errors.Is(err, ErrBadScore)) {
			t.Errorf("ScoreKeyed(%d, %d) = %q, %v", tt.correct, tt.total, got, err)
		}
	}
}

func TestOnlyScoredOutcomesBecomeEvidence(t *testing.T) {
	for outcome, want := range map[Outcome]EvidenceKind{OutcomePass: Pass, OutcomeMixed: Mixed, OutcomeFail: Fail} {
		if kind, ok := outcome.Kind(); !ok || kind != want {
			t.Errorf("%s -> %s, %v", outcome, kind, ok)
		}
	}
	if _, ok := OutcomeUnscored.Kind(); ok {
		t.Error("an answer that could not be scored must never produce evidence")
	}
}

func TestAttemptedTracksCountedProbeSets(t *testing.T) {
	records := evidenceOf(
		Evidence{Kind: Fail, Level: 2, Ref: "set-a"},
		Evidence{Kind: Pass, Level: 2, Ref: "set-a"}, // a repeat: ignored by the fold
	)
	st := Fold(records).State("px:1", Practice)
	if !st.Attempted("set-a") || st.Attempted("set-b") || st.Repeats != 1 || st.Supported != 0 {
		t.Errorf("state = %+v", st)
	}
}

func results(spec string) []CriterionResult {
	// Each letter is one criterion: upper case = required, lower case = optional;
	// a trailing + means met, - means unmet. "A+b-" is a required met, an optional unmet.
	var out []CriterionResult
	for i := 0; i+1 < len(spec); i += 2 {
		c := spec[i]
		out = append(out, CriterionResult{ID: string(c), Required: c >= 'A' && c <= 'Z', Met: spec[i+1] == '+'})
	}
	return out
}

func TestScoreRubric(t *testing.T) {
	tests := []struct {
		spec string
		want Outcome
	}{
		{"A+B+c+", OutcomePass},
		{"A+B+c-", OutcomePass}, // fewer than half unmet, all required met
		{"A+B-c+", OutcomeMixed},
		{"A-B-c+", OutcomeFail}, // more than half unmet
		{"A-B-c-", OutcomeFail},
		{"A+b-", OutcomeFail}, // exactly half unmet is not "fewer than half"
		{"A-b+", OutcomeFail},
		{"A+", OutcomePass},
		{"A-", OutcomeFail},
		{"A+B+C+d-e-", OutcomePass}, // 2 of 5 unmet
		{"A+B+C-d-e-", OutcomeFail},
	}
	for _, tt := range tests {
		got, err := ScoreRubric(results(tt.spec))
		if err != nil || got != tt.want {
			t.Errorf("%s = %q, %v; want %q", tt.spec, got, err, tt.want)
		}
	}
	if _, err := ScoreRubric(nil); !errors.Is(err, ErrBadScore) {
		t.Errorf("no criteria: %v", err)
	}
}
