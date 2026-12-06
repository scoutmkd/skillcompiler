package learning

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// PlanFor compiles requirements and evidence into a path with the real planner.
// It is the one place that does so, for saved paths and for simulations alike.
func PlanFor(reqs []Requirement, comp Competency, g PlanGraph, choices map[int]taxonomy.ID) (Plan, Analysis, error) {
	an := Analyse(reqs, comp, g, choices)
	plan, err := BuildPlan(an, comp, g)
	return plan, an, err
}

// Unit is something a person can relax as a whole: one mandatory requirement, or
// a group of alternatives in which at least one member is mandatory. Relaxing
// one member of a group alone would change nothing (the group stays mandatory
// while any member is), so a group is relaxed together.
type Unit struct {
	Key   string // "req:<skill>" or "group:<number>"
	Name  string
	Group bool
}

// MandatoryUnits lists what could be hypothetically relaxed, by name.
func MandatoryUnits(reqs []Requirement) []Unit {
	confirmed := map[int]int{}
	for _, r := range reqs {
		if r.AltGroup > 0 && (r.Importance == Must || r.Importance == Nice) {
			confirmed[r.AltGroup]++
		}
	}
	var out []Unit
	seen := map[int]bool{}
	for _, r := range reqs {
		switch {
		case r.Importance != Must:
		case r.AltGroup > 0 && confirmed[r.AltGroup] > 1:
			if seen[r.AltGroup] {
				continue
			}
			seen[r.AltGroup] = true
			var names []string
			for _, m := range reqs {
				if m.AltGroup == r.AltGroup && (m.Importance == Must || m.Importance == Nice) {
					names = append(names, m.Name)
				}
			}
			slices.Sort(names)
			out = append(out, Unit{Key: "group:" + strconv.Itoa(r.AltGroup), Name: strings.Join(names, " or "), Group: true})
		default:
			out = append(out, Unit{Key: "req:" + string(r.Skill), Name: r.Name})
		}
	}
	slices.SortFunc(out, func(a, b Unit) int { return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Key, b.Key)) })
	return out
}

// Relax returns a copy of reqs in which the units named by keys are desirable
// instead of mandatory. The original slice is not touched. A member of a group
// of alternatives can only be relaxed through its group key.
func Relax(reqs []Requirement, keys ...string) []Requirement {
	grouped := map[int]int{}
	for _, r := range reqs {
		if r.AltGroup > 0 && (r.Importance == Must || r.Importance == Nice) {
			grouped[r.AltGroup]++
		}
	}
	out := slices.Clone(reqs)
	for i, r := range out {
		if r.Importance != Must {
			continue
		}
		inGroup := r.AltGroup > 0 && grouped[r.AltGroup] > 1
		switch {
		case inGroup && slices.Contains(keys, "group:"+strconv.Itoa(r.AltGroup)):
			out[i].Importance = Nice
		case !inGroup && slices.Contains(keys, "req:"+string(r.Skill)):
			out[i].Importance = Nice
		}
	}
	return out
}

// Hypothetical is what one relaxed unit would do to the mandatory estimate. It
// is a simulation for discussion: nothing is changed, and the specification is
// the stakeholders' to change, not this tool's.
type Hypothetical struct {
	Unit       Unit
	Original   Projection
	Simulated  Projection
	Difference int // baseline minutes of mandatory work removed
	Shortfall  int // baseline minutes still beyond capacity after the change
	FitsBase   bool
	FitsUpper  bool
	Notes      []string
}

// Hypotheticals tries each unit on its own with the real planner and reports
// what would change. Units that change nothing are returned by name in
// unchanged. The results are ordered by the effort removed, then by name.
func Hypotheticals(reqs []Requirement, comp Competency, g PlanGraph, choices map[int]taxonomy.ID, base Inputs) (found []Hypothetical, unchanged []string, err error) {
	original, err := projectReqs(reqs, comp, g, choices, base)
	if err != nil {
		return nil, nil, err
	}
	for _, u := range MandatoryUnits(reqs) {
		sim, err := projectReqs(Relax(reqs, u.Key), comp, g, choices, base)
		if err != nil {
			return nil, nil, fmt.Errorf("simulate %s: %w", u.Name, err)
		}
		h := Hypothetical{Unit: u, Original: original, Simulated: sim, Difference: original.Mandatory.Base - sim.Mandatory.Base}
		c := base.Capacity
		h.Shortfall = max(0, sim.Mandatory.Base-c.Minutes)
		h.FitsBase = len(sim.Pending) == 0 && sim.Mandatory.Base <= c.Minutes
		h.FitsUpper = len(sim.Pending) == 0 && sim.Mandatory.High <= c.Minutes
		if len(sim.Pending) > len(original.Pending) {
			h.Notes = append(h.Notes, "The change leaves a group of alternatives undecided, so the estimate is incomplete.")
		}
		h.Notes = append(h.Notes, sim.Limits...)
		if h.Difference == 0 && len(sim.Pending) == len(original.Pending) {
			unchanged = append(unchanged, u.Name)
			continue
		}
		found = append(found, h)
	}
	slices.SortFunc(found, func(a, b Hypothetical) int {
		return cmp.Or(cmp.Compare(b.Difference, a.Difference), strings.Compare(a.Unit.Name, b.Unit.Name))
	})
	return found, unchanged, nil
}

func projectReqs(reqs []Requirement, comp Competency, g PlanGraph, choices map[int]taxonomy.ID, base Inputs) (Projection, error) {
	plan, _, err := PlanFor(reqs, comp, g, choices)
	if err != nil {
		return Projection{}, err
	}
	in := base
	in.Plan = plan
	return Project(in), nil
}
