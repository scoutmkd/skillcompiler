package learning

// Estimated minutes to reach each level from the one below, before a skill's
// own scaling. These are rough planning estimates, not measurements of how long
// anyone takes: every place that shows them says so.
var baseMinutes = map[Aspect][LevelProficient + 1]int{
	Concept:  {0, 60, 120, 240},
	Practice: {0, 120, 360, 720},
}

// VerifyMinutes is the estimated time of one verification step.
const VerifyMinutes = 20

// EffortMinutes estimates the time to learn an aspect from one level to
// another. percent scales it for harder or easier skills (100 is the default)
// and the result is rounded to five minutes.
func EffortMinutes(aspect Aspect, from, to Level, percent int) int {
	table := baseMinutes[aspect]
	total := 0
	for l := max(from, LevelNone) + 1; l <= min(to, LevelProficient); l++ {
		total += table[l]
	}
	scaled := total * percent / 100
	return (scaled + 2) / 5 * 5
}
