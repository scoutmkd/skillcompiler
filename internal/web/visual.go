package web

import (
	"fmt"

	"github.com/scoutmkd/skillcompiler/internal/app"
	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/simulate"
)

// counts is a change list counted by kind, for a one-line summary.
type counts struct{ Added, Removed, Changed, Kept int }

func changeCounts(cs []learning.Change) counts {
	var c counts
	for _, x := range cs {
		switch x.Kind {
		case learning.ChangeAdded:
			c.Added++
		case learning.ChangeRemoved:
			c.Removed++
		case learning.ChangeChanged:
			c.Changed++
		case learning.ChangePreserved:
			c.Kept++
		}
	}
	return c
}

// bar is the geometry of one effort range drawn against a capacity marker, in
// a 0 to 1000 coordinate space. Every number comes from the engine; this only
// scales them.
type bar struct {
	Valid, HasCap             bool
	LowX, RangeW, BaseX, CapX string
	Tone, Label               string
}

// barGeom places an estimate and a capacity on a scale whose right end is
// scale minutes. A zero scale (nothing to draw) gives an empty bar.
func barGeom(e learning.Estimate, capacity int, hasCap bool, scale int) bar {
	b := bar{HasCap: hasCap, Tone: "neutral"}
	if scale <= 0 {
		b.Label = "No preparation to show."
		return b
	}
	x := func(m int) float64 { return min(1000, 1000*float64(m)/float64(scale)) }
	f := func(v float64) string { return fmt.Sprintf("%.1f", v) }
	b.Valid = e.High > 0
	b.LowX, b.BaseX, b.CapX = f(x(e.Low)), f(max(0, x(e.Base)-2.5)), f(max(0, x(capacity)-2))
	b.RangeW = f(max(4, x(e.High)-x(e.Low)))
	if hasCap {
		switch {
		case e.High <= capacity:
			b.Tone = "fits"
		case e.Base <= capacity:
			b.Tone = "mayfit"
		default:
			b.Tone = "exceeds"
		}
	}
	b.Label = fmt.Sprintf("Mandatory preparation from %s to %s, baseline %s", exactMinutes(e.Low), exactMinutes(e.High), exactMinutes(e.Base))
	if hasCap {
		b.Label += fmt.Sprintf("; available time %s", exactMinutes(capacity))
	}
	b.Label += "."
	return b
}

// scaleFor is the shared right end of the scale for one projection: the larger
// of its upper estimate and its capacity, with a little room.
func scaleFor(p learning.Projection) int {
	return roomy(max(p.Mandatory.High, p.Capacity.Minutes))
}

// simScale is one scale for every developer, before and after a change, so that
// bars can be compared by eye.
func simScale(cards []simulate.Card) int {
	m := 0
	for _, c := range cards {
		m = max(m, c.Before.Mandatory.High, c.Before.Capacity.Minutes)
		if c.After != nil {
			m = max(m, c.After.Mandatory.High)
		}
	}
	return roomy(m)
}

func roomy(m int) int { return m + m/12 }

// lvCells classifies levels 1 to 3 for a small meter: assessed (a passed check
// covers it), learnt (an activity was finished), claimed, or empty; the target
// level is marked as well. The meter always sits next to the same facts in words.
func lvCells(st learning.AspectState, target learning.Level) []string {
	out := make([]string, 3)
	for i := range out {
		l := learning.Level(i + 1)
		switch {
		case st.Supported >= l:
			out[i] = "ass"
		case st.Completed >= l:
			out[i] = "done"
		case st.Claimed >= l:
			out[i] = "claim"
		}
		if l == target {
			out[i] += " target"
		}
	}
	return out
}

// firstCheck is the first check on the path that has an assessment to take.
func firstCheck(steps []app.StepView) *app.StepView {
	for i := range steps {
		if steps[i].Kind == learning.StepVerify && steps[i].Assessments > 0 {
			return &steps[i]
		}
	}
	return nil
}

// learnCount counts the learning activities (not checks) on a path.
func learnCount(steps []app.StepView) int {
	n := 0
	for _, s := range steps {
		if s.Kind == learning.StepLearn {
			n++
		}
	}
	return n
}

// waitsFor names the prerequisites of a step that still need learning first.
func waitsFor(s app.StepView) []string {
	var out []string
	for _, p := range s.Prereqs {
		if p.StepID != "" {
			out = append(out, p.Name)
		}
	}
	return out
}
