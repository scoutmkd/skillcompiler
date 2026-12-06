package web

import (
	"fmt"
	"html/template"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

var statusLabels = map[learning.Status]string{
	learning.StatusSupported:    "Supported by assessment",
	learning.StatusConflicting:  "Conflicting evidence",
	learning.StatusRecheck:      "Awaiting re-check",
	learning.StatusGap:          "Gap shown by a check",
	learning.StatusInconclusive: "Inconclusive check",
	learning.StatusCompleted:    "Learning completed, not assessed",
	learning.StatusSelfReported: "Self-reported, not assessed",
	learning.StatusTransferable: "Related knowledge, needs learning",
	learning.StatusPartial:      "Partly known",
	learning.StatusMissing:      "Missing",
	learning.StatusNoTarget:     "No level required",
	learning.StatusExcluded:     "Not required",
	learning.StatusUndecided:    "Unconfirmed",
}

var routeLabels = map[learning.Route]string{
	learning.RouteSolo:      "",
	learning.RouteSatisfied: "Alternative already supported",
	learning.RouteChosen:    "Route you chose",
	learning.RouteSuggested: "Suggested route",
	learning.RouteNotNeeded: "Not needed: another alternative covers it",
	learning.RoutePending:   "Alternative: choose a route",
}

var roleLabels = map[learning.Role]string{
	learning.RoleRequired:  "Required",
	learning.RoleDesirable: "Nice to have",
	learning.RoleExcluded:  "Not required",
	learning.RoleUndecided: "Unconfirmed",
}

// templateFuncs are the helpers templates may call. They only format; no
// decision is made in a template.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"importanceLabel": func(i learning.Importance) string { return importanceLabels[i] },
		"importances": func() []learning.Importance {
			return []learning.Importance{learning.Must, learning.Nice, learning.NotRequired, learning.Unconfirmed}
		},
		"levels": func() []learning.Level {
			return []learning.Level{learning.LevelNone, learning.LevelAware, learning.LevelWorking, learning.LevelProficient}
		},
		"groups": func() []int {
			out := make([]int, learning.MaxAltGroup)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		"levelNum":    func(l learning.Level) int { return int(l) },
		"levelLabel":  func(l learning.Level) string { return fmt.Sprintf("%s (%d)", l, int(l)) },
		"statusLabel": func(s learning.Status) string { return statusLabels[s] },
		"roleLabel":   func(r learning.Role) string { return roleLabels[r] },
		"routeLabel":  func(r learning.Route) string { return routeLabels[r] },
		"aspectLabel": func(a learning.Aspect) string {
			if a == learning.Concept {
				return "Concept"
			}
			return "Practice"
		},
		"kindLabel": func(k learning.EvidenceKind) string {
			switch k {
			case learning.SelfReport:
				return "Self-report"
			case learning.Pass:
				return "Check passed"
			case learning.Fail:
				return "Check failed"
			case learning.Mixed:
				return "Check inconclusive"
			case learning.Completion:
				return "Learning completed"
			case learning.Retraction:
				return "Retraction"
			}
			return string(k)
		},
		"estimate": formatMinutes,
		"levelList": func(ls []learning.Level) string {
			s := ""
			for i, l := range ls {
				if i > 0 {
					s += ", "
				}
				s += fmt.Sprint(int(l))
			}
			return s
		},
	}
}

// formatMinutes writes an estimate such as "about 2 h 30 min". The word
// "about" is deliberate: these are planning estimates, not measurements.
func formatMinutes(m int) string {
	switch {
	case m <= 0:
		return "no time needed"
	case m < 60:
		return fmt.Sprintf("about %d min", m)
	case m%60 == 0:
		return fmt.Sprintf("about %d h", m/60)
	default:
		return fmt.Sprintf("about %d h %d min", m/60, m%60)
	}
}
