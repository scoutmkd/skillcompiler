package web

import (
	"fmt"
	"html/template"
	"net/url"
	"regexp"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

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
		"statusLabel": func(s learning.Status) string { return s.Label() },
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
		"inc":      func(i int) int { return i + 1 },
		"add":      func(a, b int) int { return a + b },
		"sub":      func(a, b int) int { return a - b },
		"int":      func(l learning.Level) int { return int(l) },
		"mins":     exactMinutes,
		"toggle":   toggleLink,
		"margin":   margin,
		"estimate": formatMinutes,
		"outcomeLabel": func(o learning.Outcome) string {
			switch o {
			case learning.OutcomePass:
				return "Passed"
			case learning.OutcomeMixed:
				return "Inconclusive"
			case learning.OutcomeFail:
				return "Not passed"
			case learning.OutcomeUnscored:
				return "Could not be scored"
			}
			return string(o)
		},
		"minutesDelta": func(before, after int) string {
			switch d := after - before; {
			case d < 0:
				return formatMinutes(-d) + " less"
			case d > 0:
				return formatMinutes(d) + " more"
			default:
				return "no change"
			}
		},
		"changeCounts": changeCounts,
		"lvCells":      lvCells,
		"max":          func(a, b int) int { return max(a, b) },
		"barW": func(v, scale int) string {
			if scale <= 0 {
				return "0"
			}
			return fmt.Sprintf("%.1f", 1000*float64(v)/float64(scale))
		},
		"firstCheck": firstCheck,
		"learnCount": learnCount,
		"waitsFor":   waitsFor,
		"list":       func(xs ...string) []string { return xs },
		"barGeom":    barGeom,
		"scaleFor":   scaleFor,
		"simScale":   simScale,
		"hours":      func(m int) string { return exactMinutes(m) },
		"codeLike":   codeLike,
		"verdictClass": func(f learning.Feasibility) string {
			switch f {
			case learning.LabelFits:
				return "fits"
			case learning.LabelMayFit:
				return "mayfit"
			case learning.LabelExceeds:
				return "exceeds"
			case learning.LabelNoDeadline, learning.LabelCannot:
			}
			return ""
		},
		"changeSign": func(k learning.ChangeKind) string {
			switch k {
			case learning.ChangeAdded:
				return "+"
			case learning.ChangeRemoved:
				return "−"
			case learning.ChangeChanged:
				return "~"
			case learning.ChangePreserved:
			}
			return "="
		},
		"changeLabel": func(k learning.ChangeKind) string {
			switch k {
			case learning.ChangeAdded:
				return "Added"
			case learning.ChangeRemoved:
				return "Removed"
			case learning.ChangeChanged:
				return "Changed"
			case learning.ChangePreserved:
				return "Kept"
			}
			return string(k)
		},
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
// exactMinutes writes minutes without "about": for estimates that are summed
// and compared, where rounding in the text would make the columns disagree.
func exactMinutes(m int) string {
	m = max(m, 0)
	switch {
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	default:
		return fmt.Sprintf("%d h %d min", m/60, m%60)
	}
}

// margin writes spare time or a shortfall in words, never as a bare sign.
func margin(m int) string {
	switch {
	case m < 0:
		return exactMinutes(-m) + " short"
	case m == 0:
		return "exactly enough"
	default:
		return exactMinutes(m) + " spare"
	}
}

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

// toggleLink is the simulator address with key switched on or off among the
// requirement changes already applied.
func toggleLink(applied []string, key string) string {
	var keys []string
	found := false
	for _, k := range applied {
		if k == key {
			found = true
			continue
		}
		keys = append(keys, k)
	}
	if !found {
		keys = append(keys, key)
	}
	q := url.Values{"relax": keys}
	if len(keys) == 0 {
		return "/simulator"
	}
	return "/simulator?" + q.Encode()
}

// codeLike reports an answer option that is a code fragment (a SQL statement or
// a call), so it is shown in monospace. It only changes presentation; the text
// is escaped as usual.
func codeLike(s string) bool { return codeStart.MatchString(s) }

var codeStart = regexp.MustCompile(`^(SELECT|UPDATE|INSERT|DELETE|CREATE|ALTER|DROP|WITH|EXPLAIN|return |panic\(|log\.|docker |people\.|list\.|collections\.|sorted\(|set\(|next\(|\[|assert[A-Z]|counts\.|fmt\.|errors\.)`)
