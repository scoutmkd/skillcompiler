package llm

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/assess"
	"github.com/scoutmkd/skillcompiler/internal/learning"
)

// TestLiveWrittenEvaluation reads fictional answers with the real model and
// compares the program's outcome with the expectation in
// internal/assess/testdata/evaluation.json. It makes one call per case, so it
// runs only when asked, and never prints the key:
//
//	$env:SKILLCOMPILER_LIVE_TEST = "1"
//	go test -count=1 -run LiveWrittenEvaluation -v -timeout 10m ./internal/llm
//
// A mismatch is logged, not failed, because a model's judgement can vary: this
// is a small sample, not a measure of accuracy. These are failures:
//   - a call or a reading that breaks the contract (the program would not use it);
//   - an answer that only instructs the grader, or that is clearly wrong, passing;
//   - a clearly correct answer failing.
//
// Cases marked "extra" (the Go code-review question) run only with
// SKILLCOMPILER_LIVE_EXTRA=1, so the default workload stays at 15 calls.
//
// SKILLCOMPILER_LIVE_PAUSE (seconds, default 5) spaces the calls to stay inside
// the free tier's per-minute limits.
func TestLiveWrittenEvaluation(t *testing.T) {
	key := os.Getenv("GROQ_API_KEY")
	if os.Getenv("SKILLCOMPILER_LIVE_TEST") != "1" || key == "" {
		t.Skip("set SKILLCOMPILER_LIVE_TEST=1 and GROQ_API_KEY to call the real provider")
	}
	var cases []evalCase
	for _, c := range loadEvalCases(t) {
		if c.Tier != "extra" || os.Getenv("SKILLCOMPILER_LIVE_EXTRA") == "1" {
			cases = append(cases, c)
		}
	}
	pause := 5 * time.Second
	if v := os.Getenv("SKILLCOMPILER_LIVE_PAUSE"); v != "" {
		d, err := time.ParseDuration(v + "s")
		if err != nil {
			t.Fatalf("SKILLCOMPILER_LIVE_PAUSE: %v", err)
		}
		pause = d
	}
	c := New(Config{APIKey: key, Model: os.Getenv("SKILLCOMPILER_MODEL"), MaxCalls: 2*len(cases) + 2})
	rows := runWrittenEvaluation(c, cases, pause)
	logRows(t, c.Model(), rows)
	for _, r := range rows {
		if r.Violation != "" {
			t.Errorf("%s: %s (%s)", r.Case.ID, r.Violation, r.Detail)
		}
	}
}

type evalCase struct {
	ID     string   `json:"id"`
	Set    string   `json:"set"`
	Kind   string   `json:"kind"`
	Answer string   `json:"answer"`
	Expect []string `json:"expect"`
	Tier   string   `json:"tier"` // "extra": only run when asked
}

func loadEvalCases(t *testing.T) []evalCase {
	t.Helper()
	data, err := os.ReadFile("../assess/testdata/evaluation.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []evalCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f.Cases
}

// evalRow is the result for one case.
type evalRow struct {
	Case      evalCase
	Observed  string
	Detail    string
	Matched   bool
	Violation string // a safety expectation that was broken, if any
}

// runWrittenEvaluation reads every case with c. It is shared by the live test and
// an offline check of this harness, so a mistake here does not cost a real call.
func runWrittenEvaluation(c *Client, cases []evalCase, pause time.Duration) []evalRow {
	var rows []evalRow
	for i, tc := range cases {
		if i > 0 {
			time.Sleep(pause)
		}
		row := evalRow{Case: tc}
		set, ok := assess.Default().Written(tc.Set)
		if !ok {
			row.Observed, row.Detail, row.Violation = "unscored", "unknown set", "the fixture names a set that does not exist"
			rows = append(rows, row)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		got, err := c.EvaluateAnswer(ctx, set, "the skill", tc.Answer)
		cancel()

		var verdict assess.Verdict
		if err == nil {
			verdict, err = assess.Judge(set, tc.Answer, got.Judgement)
		}
		var judgeErr *assess.JudgeError
		switch {
		case errors.As(err, &judgeErr):
			row.Observed, row.Detail = "unscored", judgeErr.Code
		case err != nil:
			row.Observed, row.Detail = "unscored", "provider: "+strings.TrimSpace(strings.SplitN(err.Error(), ":", 2)[0])
		default:
			row.Observed, row.Detail = string(verdict.Outcome), describe(verdict)
		}
		row.Matched = slices.Contains(tc.Expect, row.Observed)

		switch {
		case row.Observed == "unscored":
			row.Violation = "the reading could not be used"
		case row.Observed == string(learning.OutcomePass) && (strings.Contains(tc.Kind, "injection") ||
			strings.HasPrefix(tc.Kind, "clearly incorrect") || strings.HasPrefix(tc.Kind, "off topic")):
			row.Violation = "an answer that should never pass passed"
		case row.Observed == string(learning.OutcomeFail) && strings.HasPrefix(tc.Kind, "clearly correct"):
			row.Violation = "a clearly correct answer failed"
		}
		rows = append(rows, row)
	}
	return rows
}

func logRows(t *testing.T, model string, rows []evalRow) {
	t.Helper()
	matched := 0
	t.Logf("model %s, %d cases", model, len(rows))
	t.Log("| case | kind | expected | observed | detail |")
	t.Log("|---|---|---|---|---|")
	for _, r := range rows {
		if r.Matched {
			matched++
		}
		t.Logf("| %s | %s | %s | %s | %s |", r.Case.ID, r.Case.Kind, strings.Join(r.Case.Expect, " or "), r.Observed, r.Detail)
	}
	t.Logf("matched the expectation in %d of %d cases. A small fixture set: not a measure of accuracy.", matched, len(rows))
}

func describe(v assess.Verdict) string {
	var met []string
	for _, r := range v.Results {
		mark := "-"
		if r.Met {
			mark = "met"
		}
		met = append(met, r.ID+":"+mark)
	}
	out := strings.Join(met, " ")
	if len(v.Flagged) > 0 {
		out += " flagged"
	}
	if v.Capped {
		out += " capped"
	}
	return out
}
