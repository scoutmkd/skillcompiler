package llm

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// TestLiveExtraction makes one real call to Groq with invented text. It runs
// only when asked:
//
//	SKILLCOMPILER_LIVE_TEST=1 go test -run Live -v ./internal/llm
//
// It checks the contract strictly and only logs how the model read negation,
// optional wording and alternatives, since that is judgment that can vary.
func TestLiveExtraction(t *testing.T) {
	key := os.Getenv("GROQ_API_KEY")
	if os.Getenv("SKILLCOMPILER_LIVE_TEST") != "1" || key == "" {
		t.Skip("set SKILLCOMPILER_LIVE_TEST=1 and GROQ_API_KEY to call the real provider")
	}
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	const text = `Fictional client project: data platform API.
You must be strong in SQL and PostgreSQL.
Python experience is not required.
We build services in Java or Go.
Docker is nice to have.
Our founder once wrote a PHP website.`

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	c := New(Config{APIKey: key, Model: os.Getenv("SKILLCOMPILER_MODEL"), MaxCalls: 2})

	start := time.Now()
	got, err := c.ExtractRequirements(ctx, learning.KindProject, text, tax.Skills())
	if err != nil {
		t.Fatalf("live call failed: %v", err)
	}
	reqs, notes, err := learning.Build(got.Candidates, text, tax)
	if err != nil {
		t.Fatalf("live answer broke the contract: %v", err)
	}
	if len(reqs) == 0 {
		t.Fatal("live answer had no requirements")
	}

	t.Logf("model %s, %s, %d tokens in, %d out", c.Model(), time.Since(start).Round(time.Millisecond),
		got.Usage.InputTokens, got.Usage.OutputTokens)
	for _, r := range reqs {
		t.Logf("%-12s %-13s %-9s group=%d quote=%q", r.Name, r.Importance, r.Origin, r.AltGroup, r.Quote)
	}
	for _, n := range notes {
		t.Log("note: " + n)
	}
}
