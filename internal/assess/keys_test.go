package assess

import (
	"encoding/json"
	"os"
	"testing"
)

// The text of every keyed answer is pinned in testdata/keys.json, separately
// from the bank. Rewording options once moved a wrong statement under a
// question's key (go-concept-2-b/q3), and nothing noticed: the other bank tests
// only measure lengths and positions.
//
// If this fails, read the question and confirm that the keyed option is still
// the correct one before updating testdata/keys.json, and raise the set's
// version.
func TestKeyedAnswersAreTheReviewedOnes(t *testing.T) {
	raw, err := os.ReadFile("testdata/keys.json")
	if err != nil {
		t.Fatal(err)
	}
	var reviewed map[string]string
	if err := json.Unmarshal(raw, &reviewed); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, set := range Default().All() {
		for _, q := range set.Questions {
			id := set.ID + "/" + q.ID
			keyed := ""
			for _, o := range q.Options {
				if o.ID == q.Correct {
					keyed = o.Text
				}
			}
			if want, ok := reviewed[id]; !ok {
				t.Errorf("%s: no reviewed answer on file", id)
			} else if keyed != want {
				t.Errorf("%s: the keyed answer is\n  %q\nbut the reviewed answer is\n  %q", id, keyed, want)
			}
			seen++
		}
	}
	if seen != len(reviewed) {
		t.Errorf("%d questions in the bank, %d reviewed answers on file", seen, len(reviewed))
	}
}
