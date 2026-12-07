package llm

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Audit finding L-01: replies are checked against the schema's shape locally,
// whatever the provider enforced.

const validItem = `{"skill_id":"px:92","name":"SQL","concept_level":0,"practice_level":2,"importance":"must","origin":"explicit","quote":"strong SQL","alt_group":0}`

func TestExtractionShapeIsCheckedLocally(t *testing.T) {
	item := func(edit func(string) string) string { return `{"requirements":[` + edit(validItem) + `]}` }
	same := func(s string) string { return s }
	tooMany := `{"requirements":[` + strings.TrimSuffix(strings.Repeat(validItem+",", MaxCandidates+1), ",") + `]}`
	cases := []struct {
		name, content string
		ok            bool
	}{
		{"valid", item(same), true},
		{"valid, empty", `{"requirements":[]}`, true},
		{"valid, at the item limit", `{"requirements":[` + strings.TrimSuffix(strings.Repeat(validItem+",", MaxCandidates), ",") + `]}`, true},
		{"valid, trailing white space", item(same) + "\n  ", true},
		{"audit schema_gap reply", `{"requirements":[{"skill_id":"px:92","practice_level":2,"importance":"must","origin":"explicit","quote":"Fictional SQL","extra":true}],"extra":true}`, false},
		{"missing item field", item(func(s string) string { return strings.Replace(s, `"name":"SQL",`, "", 1) }), false},
		{"unexpected item field", item(func(s string) string { return strings.Replace(s, `}`, `,"extra":1}`, 1) }), false},
		{"unexpected top-level field", strings.Replace(item(same), `]}`, `],"note":"x"}`, 1), false},
		{"missing requirements", `{}`, false},
		{"null requirements", `{"requirements":null}`, false},
		{"null field", item(func(s string) string { return strings.Replace(s, `"quote":"strong SQL"`, `"quote":null`, 1) }), false},
		{"string for a number", item(func(s string) string { return strings.Replace(s, `"practice_level":2`, `"practice_level":"2"`, 1) }), false},
		{"fraction for a number", item(func(s string) string { return strings.Replace(s, `"alt_group":0`, `"alt_group":0.5`, 1) }), false},
		{"number for a string", item(func(s string) string { return strings.Replace(s, `"name":"SQL"`, `"name":7`, 1) }), false},
		{"key in another case", item(func(s string) string { return strings.Replace(s, `"name"`, `"Name"`, 1) }), false},
		{"item not an object", `{"requirements":["SQL"]}`, false},
		{"top level not an object", `[` + item(same) + `]`, false},
		{"second JSON value", item(same) + `{"requirements":[]}`, false},
		{"trailing text", item(same) + ` done`, false},
		{"too many items", tooMany, false},
		{"not JSON", `requirements: SQL`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseExtraction(tc.content)
			if tc.ok != (err == nil) {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}
			if err != nil && !errors.Is(err, errShape) {
				t.Errorf("error does not say the shape is wrong: %v", err)
			}
			if tc.name == "valid" && (len(got) != 1 || got[0].SkillID != "px:92" || got[0].Practice != 2 || got[0].Quote != "strong SQL") {
				t.Errorf("decoded %+v", got)
			}
		})
	}
}

func TestEvaluationShapeIsCheckedLocally(t *testing.T) {
	const crit = `{"id":"c1","met":true,"uncertain":false,"quote":"a quoted passage","explanation":"why"}`
	valid := fmt.Sprintf(`{"refused":false,"criteria":[%s],"feedback":"advice"}`, crit)
	cases := []struct {
		name, content string
		ok            bool
	}{
		{"valid", valid, true},
		{"second JSON value", valid + valid, false},
		{"trailing text", valid + " thanks", false},
		{"missing field", strings.Replace(valid, `,"feedback":"advice"`, "", 1), false},
		{"unexpected field", strings.Replace(valid, `"feedback"`, `"grade":"A","feedback"`, 1), false},
		{"null criteria", `{"refused":false,"criteria":null,"feedback":""}`, false},
		{"null in a criterion", strings.Replace(valid, `"met":true`, `"met":null`, 1), false},
		{"missing criterion field", strings.Replace(valid, `,"explanation":"why"`, "", 1), false},
		{"string for a boolean", strings.Replace(valid, `"refused":false`, `"refused":"false"`, 1), false},
		{"key in another case", strings.Replace(valid, `"met"`, `"Met"`, 1), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			j, err := parseEvaluation(tc.content)
			if tc.ok != (err == nil) {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}
			if tc.ok && (len(j.Criteria) != 1 || !j.Criteria[0].Met || j.Criteria[0].Quote != "a quoted passage" || j.Feedback != "advice") {
				t.Errorf("decoded %+v", j)
			}
		})
	}
}
