package assess

import (
	"fmt"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

// Statement is what an assessment result does and does not show. Every word of
// it comes from a template: a model never writes it.
type Statement struct {
	Headline  string // the result in one line
	Shows     string // what was demonstrated
	Uncertain string // what remains unknown
	Limit     string // what kind of evidence this is
}

// Limitation says what kind of evidence a keyed assessment is. Practice sets
// ask about realistic situations; they are reasoning checks, not a test of
// whether someone can implement and operate a system.
func Limitation(aspect learning.Aspect) string {
	if aspect == learning.Practice {
		return "These are scenario questions answered by choosing an option. They assess applied reasoning. " +
			"They are not proof that you can write, run or operate production code, and no code of yours is run."
	}
	return "These are conceptual multiple-choice questions. They assess understanding of how things work. " +
		"They do not show that you can build or run anything."
}

// Explain describes an outcome for a probe set. counted is false for a repeat of
// a probe set that was used before: the attempt stays on record but changes nothing.
func Explain(set ProbeSet, skillName string, correct int, outcome learning.Outcome, counted bool) Statement {
	where := fmt.Sprintf("%s, %s aspect, level %d (%s)", skillName, set.Aspect, int(set.Level), set.Level)
	st := Statement{
		Headline: fmt.Sprintf("%d of %d correct", correct, len(set.Questions)),
		Limit:    Limitation(set.Aspect),
	}
	if !counted {
		st.Shows = "You have already taken this probe set. This attempt is kept in your history, but a repeat does not count as new evidence, so nothing about your level changed."
		st.Uncertain = "Whatever was uncertain before is still uncertain. A different probe set, when one exists, or finishing the learning first can settle it."
		return st
	}
	switch outcome {
	case learning.OutcomePass:
		st.Shows = fmt.Sprintf("All three answers were correct. This supports %s, and nothing above it.", where)
		st.Uncertain = "Three questions cannot cover a whole skill. Higher levels and the other aspect are not supported by this result."
	case learning.OutcomeMixed:
		st.Shows = fmt.Sprintf("Two of three answers were correct. That is inconclusive for %s: your level is neither raised nor lowered.", where)
		st.Uncertain = "One miss could be a slip or a real gap, and three questions cannot tell which. A different probe set or more learning can settle it."
	case learning.OutcomeFail:
		st.Shows = fmt.Sprintf("Fewer than two answers were correct, which shows a gap at %s. Earlier passes, claims and completed work stay on record.", where)
		st.Uncertain = "A short check can be unlucky. Learning is added to your path, and a new check afterwards will settle it."
	case learning.OutcomeUnscored:
		st.Shows = "This attempt could not be scored."
		st.Uncertain = "Nothing was recorded about your level."
	}
	return st
}
