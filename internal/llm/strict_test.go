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

// Audit finding R-01: an error about a malformed reply is logged, so it must
// not carry anything from the reply. The sentinel stands for a value the model
// echoed from the user's text; each case puts it where encoding/json would
// quote it.
func TestShapeErrorsCarryNothingFromTheReply(t *testing.T) {
	const sentinel = "17307264150216119949038881531"
	item := func(old, new string) string {
		return `{"requirements":[` + strings.Replace(validItem, old, new, 1) + `]}`
	}
	const crit = `{"id":"c1","met":true,"uncertain":false,"quote":"q","explanation":"e"}`
	eval := `{"refused":false,"criteria":[` + crit + `],"feedback":"f"}`
	cases := []struct {
		name, content string
		parse         func(string) error
	}{
		{"number out of range", item(`"practice_level":2`, `"practice_level":`+sentinel), extraction},
		{"negative number out of range", item(`"alt_group":0`, `"alt_group":-`+sentinel), extraction},
		{"fraction", item(`"concept_level":0`, `"concept_level":0.`+sentinel), extraction},
		{"string for a number", item(`"practice_level":2`, `"practice_level":"`+sentinel+`"`), extraction},
		{"number for a string", item(`"name":"SQL"`, `"name":`+sentinel), extraction},
		{"unknown field named by the reply", item(`"alt_group":0`, `"alt_group":0,"`+sentinel+`":1`), extraction},
		{"syntax error at the value", `{"requirements":[` + sentinel + `x]}`, extraction},
		{"bad character", `{"requirements":[{"skill_id":` + "S" + sentinel + `}]}`, extraction},
		{"cut off", `{"requirements":[{"skill_id":"` + sentinel, extraction},
		{"trailing value", item("", "") + sentinel, extraction},
		{"top level not an object", `"` + sentinel + `"`, extraction},
		{"criterion number for a boolean", strings.Replace(eval, `"met":true`, `"met":`+sentinel, 1), evaluation},
		{"criterion string for a boolean", strings.Replace(eval, `"met":true`, `"met":"`+sentinel+`"`, 1), evaluation},
		{"root number for a boolean", strings.Replace(eval, `"refused":false`, `"refused":`+sentinel, 1), evaluation},
		{"root syntax error", `{"refused":` + sentinel + `x`, evaluation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.parse(tc.content)
			if err == nil || !errors.Is(err, errShape) {
				t.Fatalf("err = %v, want a shape error", err)
			}
			for _, leak := range []string{sentinel, sentinel[:8], "S1730"} {
				if strings.Contains(err.Error(), leak) {
					t.Fatalf("the error quotes the reply: %v", err)
				}
			}
		})
	}
	// A wrong type is still named by its schema field, which is useful in a log.
	err := extraction(item(`"practice_level":2`, `"practice_level":`+sentinel))
	if !strings.Contains(err.Error(), `"practice_level"`) {
		t.Errorf("the field is not named: %v", err)
	}
}

func extraction(content string) error { _, err := parseExtraction(content); return err }
func evaluation(content string) error { _, err := parseEvaluation(content); return err }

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
