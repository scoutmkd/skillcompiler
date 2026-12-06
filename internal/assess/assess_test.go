package assess

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/scoutmkd/skillcompiler"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

const goodSet = `{"sets":[{"id":"t-concept-1-a","version":1,"skill":"px:92","aspect":"concept","level":1,"title":"T","format":"keyed","questions":[
 {"id":"q1","kind":"concept","prompt":"One?","options":["a1","a2","a3","a4"],"correct":"b","why":"Because."},
 {"id":"q2","kind":"concept","prompt":"Two?","options":["b1","b2","b3","b4"],"correct":"c","why":"Because."},
 {"id":"q3","kind":"concept","prompt":"Three?","options":["c1","c2","c3","c4"],"correct":"a","why":"Because."}]}]}`

func load(t *testing.T, json string) (*Bank, error) {
	t.Helper()
	return Load(fstest.MapFS{"bank/t.json": {Data: []byte(json)}})
}

func TestScoreTheKey(t *testing.T) {
	b, err := load(t, goodSet)
	if err != nil {
		t.Fatal(err)
	}
	set, _ := b.Set("t-concept-1-a")
	for _, tt := range []struct {
		name    string
		answers map[string]string
		correct int
	}{
		{"all right", map[string]string{"q1": "b", "q2": "c", "q3": "a"}, 3},
		{"two right", map[string]string{"q1": "b", "q2": "c", "q3": "d"}, 2},
		{"none right", map[string]string{"q1": "a", "q2": "a", "q3": "b"}, 0},
	} {
		res, err := Score(set, tt.answers)
		if err != nil || res.Correct != tt.correct || res.Total != 3 || len(res.Answers) != 3 {
			t.Errorf("%s: %+v, %v", tt.name, res, err)
		}
	}
}

func TestScoreRefusesSubmissionsThatAreNotWhole(t *testing.T) {
	b, _ := load(t, goodSet)
	set, _ := b.Set("t-concept-1-a")
	for name, tt := range map[string]struct {
		answers map[string]string
		want    error
	}{
		"missing answer":    {map[string]string{"q1": "b", "q2": "c"}, ErrUnanswered},
		"empty answer":      {map[string]string{"q1": "b", "q2": "c", "q3": ""}, ErrUnanswered},
		"unknown question":  {map[string]string{"q1": "b", "q2": "c", "q3": "a", "q9": "a"}, ErrBadAnswer},
		"unknown option":    {map[string]string{"q1": "b", "q2": "c", "q3": "z"}, ErrBadAnswer},
		"question of other": {map[string]string{"x/q1": "b", "q2": "c", "q3": "a"}, ErrBadAnswer},
	} {
		if _, err := Score(set, tt.answers); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
}

func TestLoadRejectsBrokenSets(t *testing.T) {
	broken := map[string]string{
		"two questions": strings.Replace(goodSet, `,
 {"id":"q3","kind":"concept","prompt":"Three?","options":["c1","c2","c3","c4"],"correct":"a","why":"Because."}`, "", 1),
		"key not an option":        strings.Replace(goodSet, `"correct":"b"`, `"correct":"e"`, 1),
		"three options":            strings.Replace(goodSet, `["a1","a2","a3","a4"]`, `["a1","a2","a3"]`, 1),
		"repeated option":          strings.Replace(goodSet, `["a1","a2","a3","a4"]`, `["a1","a1","a3","a4"]`, 1),
		"bad level":                strings.Replace(goodSet, `"level":1`, `"level":4`, 1),
		"practice needs scenarios": strings.Replace(goodSet, `"aspect":"concept"`, `"aspect":"practice"`, 1),
		"unknown field":            strings.Replace(goodSet, `"title":"T"`, `"title":"T","hint":"x"`, 1),
		"no explanation":           strings.Replace(goodSet, `"why":"Because."}`, `"why":""}`, 1),
		"not keyed":                strings.Replace(goodSet, `"format":"keyed"`, `"format":"rubric"`, 1),
	}
	for name, doc := range broken {
		if _, err := load(t, doc); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Load(fstest.MapFS{"bank/a.json": {Data: []byte(goodSet)}, "bank/b.json": {Data: []byte(goodSet)}}); err == nil {
		t.Error("a duplicate probe set ID was accepted")
	}
}

func TestViewsCarryNoKey(t *testing.T) {
	b, _ := load(t, goodSet)
	set, _ := b.Set("t-concept-1-a")
	typ := reflect.TypeOf(QuestionView{})
	for i := range typ.NumField() {
		if name := typ.Field(i).Name; name == "Correct" || name == "Why" {
			t.Errorf("QuestionView has the field %s: it would expose the answer before submission", name)
		}
	}
	for _, v := range set.Views() {
		if v.ID == "" || len(v.Options) != 4 {
			t.Errorf("view = %+v", v)
		}
	}
}

func TestLookupIsExactlyBySkillAspectAndLevel(t *testing.T) {
	b := Default()
	if got := b.For("px:92", learning.Practice, learning.LevelWorking); len(got) < 2 {
		t.Errorf("SQL practice 2 should offer an alternative set for a genuine recheck, got %d", len(got))
	}
	if got := b.For("px:92", learning.Practice, learning.LevelAware); len(got) != 0 {
		t.Errorf("no practice set at level 1 exists, and a higher level must not stand in: %v", got)
	}
	if got := b.For("px:9999", learning.Concept, learning.LevelWorking); len(got) != 0 {
		t.Errorf("unknown skill: %v", got)
	}
}

// The built-in bank is part of the product, so its quality is tested.
func TestBuiltInBank(t *testing.T) {
	b := Default()
	tax, err := taxonomy.Load(skillcompiler.SkillsJSON)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Validate(tax); err != nil {
		t.Fatal(err)
	}

	// The skills the demo scenarios rely on have every concept level and practice
	// at levels 2 and 3.
	for _, skill := range []taxonomy.ID{"px:92", "px:14", "px:52", "px:56", "px:75", "px:13"} {
		for _, c := range []struct {
			aspect learning.Aspect
			level  learning.Level
		}{{learning.Concept, 1}, {learning.Concept, 2}, {learning.Concept, 3}, {learning.Practice, 2}, {learning.Practice, 3}} {
			if len(b.For(skill, c.aspect, c.level)) == 0 {
				t.Errorf("%s %s level %d has no probe set", skill, c.aspect, c.level)
			}
		}
	}

	position := map[string]int{}
	longest, shortest, total := 0, 0, 0
	var ratio float64 // sum of key length / mean distractor length
	prompts := map[string]string{}
	for _, set := range b.All() {
		for _, q := range set.Questions {
			total++
			position[q.Correct]++
			var maxLen, minLen, correctLen, otherLen, otherSum int
			minLen = 1 << 30
			for _, o := range q.Options {
				maxLen = max(maxLen, len(o.Text))
				minLen = min(minLen, len(o.Text))
				if o.ID != q.Correct {
					otherLen = max(otherLen, len(o.Text))
					otherSum += len(o.Text)
				}
				lower := strings.ToLower(o.Text)
				if strings.Contains(lower, "all of the above") || strings.Contains(lower, "none of the above") ||
					strings.Contains(lower, "http://") || strings.Contains(lower, "https://") {
					t.Errorf("%s/%s: option %q", set.ID, q.ID, o.Text)
				}
				if o.ID == q.Correct {
					correctLen = len(o.Text)
				}
			}
			if correctLen == maxLen {
				longest++
			}
			if correctLen == minLen {
				shortest++
			}
			ratio += float64(correctLen) * float64(len(q.Options)-1) / float64(otherSum)
			if correctLen > 2*otherLen {
				t.Errorf("%s/%s: the key is far longer than the other options", set.ID, q.ID)
			}
			if other, dup := prompts[q.Prompt]; dup {
				t.Errorf("%s/%s repeats the prompt of %s", set.ID, q.ID, other)
			}
			prompts[q.Prompt] = set.ID + "/" + q.ID
			if !strings.HasSuffix(strings.TrimSpace(q.Prompt), "?") && !strings.HasSuffix(strings.TrimSpace(q.Prompt), ".") {
				t.Errorf("%s/%s: the prompt is not a sentence or a question", set.ID, q.ID)
			}
		}
	}
	// A key that is always in the same place, or always the longest option, would
	// let a guesser pass without knowing the skill.
	for _, id := range []string{"a", "b", "c", "d"} {
		if share := float64(position[id]) / float64(total); share < 0.15 || share > 0.35 {
			t.Errorf("the key is option %s in %.0f%% of the questions", id, share*100)
		}
	}
	// With four options a key placed at random is the longest about a quarter of
	// the time. Before the M7 rewrite it was 73%; the bound keeps the cue from
	// returning, in either direction.
	if share := float64(longest) / float64(total); share > 0.35 {
		t.Errorf("the key is the longest option in %.0f%% of the questions", share*100)
	}
	if share := float64(shortest) / float64(total); share > 0.35 {
		t.Errorf("the key is the shortest option in %.0f%% of the questions", share*100)
	}
	if mean := ratio / float64(total); mean < 0.9 || mean > 1.1 {
		t.Errorf("the key is on average %.2f times as long as a distractor", mean)
	}
	t.Logf("%d probe sets, %d questions, key longest in %d, shortest in %d, length ratio %.2f, positions %v",
		len(b.All()), total, longest, shortest, ratio/float64(total), position)
}

func TestExplainIsHonestAboutWhatIsShown(t *testing.T) {
	b, _ := load(t, goodSet)
	set, _ := b.Set("t-concept-1-a")
	pass := Explain(set, "SQL", 3, learning.OutcomePass, true)
	if !strings.Contains(pass.Shows, "nothing above it") || !strings.Contains(pass.Limit, "do not show that you can build or run anything") {
		t.Errorf("pass = %+v", pass)
	}
	repeat := Explain(set, "SQL", 3, learning.OutcomePass, false)
	if !strings.Contains(repeat.Shows, "does not count") || strings.Contains(repeat.Shows, "supports") {
		t.Errorf("a repeat must not be described as support: %+v", repeat)
	}
	for _, o := range []learning.Outcome{learning.OutcomePass, learning.OutcomeMixed, learning.OutcomeFail} {
		text := strings.ToLower(Explain(set, "SQL", 2, o, true).Shows + Explain(set, "SQL", 2, o, true).Uncertain)
		for _, banned := range []string{"guarantee", "production-ready", "expert", "proficient developer"} {
			if strings.Contains(text, banned) {
				t.Errorf("%s statement overclaims with %q", o, banned)
			}
		}
	}
	practice := Limitation(learning.Practice)
	if !strings.Contains(practice, "not proof") || !strings.Contains(practice, "no code of yours is run") {
		t.Errorf("practice limitation = %q", practice)
	}
}
