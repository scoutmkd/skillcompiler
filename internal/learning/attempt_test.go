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
