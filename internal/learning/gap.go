package learning

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Graph is the part of the taxonomy that gap analysis needs. It is declared
// here, where it is used, so tests can supply a few lines of fake data.
type Graph interface {
	Transfers(to taxonomy.ID) []taxonomy.Transfer
	EffortPercent(taxonomy.ID) int
}

// Role is what a requirement means for the path once the developer has judged it.
type Role string

// The roles. Only required and desirable requirements produce work; an
// unconfirmed one produces none until somebody decides about it.
const (
	RoleRequired  Role = "required"
	RoleDesirable Role = "desirable"
	RoleExcluded  Role = "excluded"
	RoleUndecided Role = "undecided"
)

// RoleOf maps an importance to its role.
func RoleOf(i Importance) Role {
	switch i {
	case Must:
		return RoleRequired
	case Nice:
		return RoleDesirable
	case NotRequired:
		return RoleExcluded
	case Unconfirmed:
		return RoleUndecided
	default:
		return RoleUndecided // an unknown importance never counts as a decision
	}
}

// Route says how a requirement in an alternative group is treated.
type Route string

// The routes. A requirement outside any group has RouteSolo.
const (
	RouteSolo      Route = "solo"
	RouteSatisfied Route = "satisfied"  // this alternative is already supported
	RouteChosen    Route = "chosen"     // the developer picked it
	RouteSuggested Route = "suggested"  // clearly the least work; the developer may change it
	RouteNotNeeded Route = "not_needed" // another alternative covers the group
	RoutePending   Route = "pending"    // several fit equally well: the developer must choose
)

// OnPath reports whether a requirement with this route produces work.
func (r Route) OnPath() bool {
	return r == RouteSolo || r == RouteChosen || r == RouteSuggested || r == RouteSatisfied
}

// AspectGap is the judgement of one aspect of one requirement.
type AspectGap struct {
	Aspect  Aspect
	Target  Level
	State   AspectState
	Verdict Verdict
	Minutes int // estimated work that remains, in minutes
}

// ReqGap is one requirement compared with the developer's evidence.
type ReqGap struct {
	Req     Requirement
	Role    Role
	Must    bool // required, or an alternative in a group that has a required member
	Aspects []AspectGap
	Status  Status // the requirement's own status: its weakest aspect
	Route   Route
	Minutes int // estimated work on the requirement's own aspects
}

// GroupGap describes a set of alternatives and how it is resolved.
type GroupGap struct {
	Number  int
	Members []taxonomy.ID // sorted by name
	Names   []string      // same order
	Route   Route         // RouteSatisfied, RouteChosen, RouteSuggested or RoutePending
	Chosen  taxonomy.ID   // the member whose route applies, empty when pending
	Note    string
}

// Analysis is the result of comparing confirmed requirements with a profile.
type Analysis struct {
	Reqs   []ReqGap
	Groups []GroupGap
}

// Gap returns the analysis of one skill, if it was analysed.
func (a Analysis) Gap(skill taxonomy.ID) (ReqGap, bool) {
	for _, g := range a.Reqs {
		if g.Req.Skill == skill {
			return g, true
		}
	}
	return ReqGap{}, false
}

// Analyse compares requirements with the developer's competency.
//
// Excluded and unconfirmed requirements are listed but never produce work.
// Alternatives are resolved in this order: an alternative that is already
// supported satisfies its group; otherwise the developer's choice applies;
// otherwise the one with clearly the least estimated work is suggested; and when
// several fit equally well the group stays pending and nothing is chosen for the
// developer. The result does not depend on the order of reqs.
func Analyse(reqs []Requirement, comp Competency, g Graph, choices map[int]taxonomy.ID) Analysis {
	groupMust := map[int]bool{}
	members := map[int][]int{} // group number to indexes of confirmed members
	for i, r := range reqs {
		role := RoleOf(r.Importance)
		if r.AltGroup > 0 && (role == RoleRequired || role == RoleDesirable) {
			members[r.AltGroup] = append(members[r.AltGroup], i)
			groupMust[r.AltGroup] = groupMust[r.AltGroup] || role == RoleRequired
		}
	}

	var an Analysis
	byGroup := map[int][]int{} // group number to indexes into an.Reqs
	for _, r := range reqs {
		gap := analyseOne(r, comp, g)
		inGroup := r.AltGroup > 0 && len(members[r.AltGroup]) > 1 && (gap.Role == RoleRequired || gap.Role == RoleDesirable)
		if inGroup {
			gap.Must = groupMust[r.AltGroup]
			gap = reassess(gap, comp, g)
			byGroup[r.AltGroup] = append(byGroup[r.AltGroup], len(an.Reqs))
		}
		an.Reqs = append(an.Reqs, gap)
	}

	numbers := make([]int, 0, len(byGroup))
	for n := range byGroup {
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	for _, n := range numbers {
		an.Groups = append(an.Groups, resolveGroup(n, byGroup[n], an.Reqs, choices[n]))
	}

	slices.SortFunc(an.Reqs, func(a, b ReqGap) int {
		return cmp.Or(
			cmp.Compare(roleOrder(a.Role), roleOrder(b.Role)),
			strings.Compare(a.Req.Name, b.Req.Name),
			strings.Compare(string(a.Req.Skill), string(b.Req.Skill)),
		)
	})
	return an
}

func roleOrder(r Role) int {
	switch r {
	case RoleRequired:
		return 0
	case RoleDesirable:
		return 1
	case RoleUndecided:
		return 2
	case RoleExcluded:
		return 3
	default:
		return 3
	}
}

// analyseOne judges a requirement on its own, ignoring any alternative group.
func analyseOne(r Requirement, comp Competency, g Graph) ReqGap {
	gap := ReqGap{Req: r, Role: RoleOf(r.Importance), Must: r.Importance == Must, Route: RouteSolo}
	switch gap.Role {
	case RoleExcluded:
		gap.Status = StatusExcluded
		return gap
	case RoleUndecided:
		gap.Status = StatusUndecided
		return gap
	case RoleRequired, RoleDesirable:
		// analysed below
	}
	return reassess(gap, comp, g)
}

// reassess fills in the aspects of a confirmed requirement. It runs again once
// a group has told the requirement whether it counts as required.
func reassess(gap ReqGap, comp Competency, g Graph) ReqGap {
	r := gap.Req
	gap.Aspects, gap.Minutes = nil, 0
	for _, a := range Aspects {
		target := r.Concept
		if a == Practice {
			target = r.Practice
		}
		if target == LevelNone {
			continue
		}
		st := comp.State(r.Skill, a)
		v := Assess(st, target, gap.Must, transferCredit(comp, g, r.Skill, a, target))
		minutes := 0
		switch v.Action {
		case ActionLearn:
			minutes = EffortMinutes(a, v.From, target, g.EffortPercent(r.Skill))
		case ActionVerify:
			minutes = VerifyMinutes
		case ActionNone:
			// nothing left to do
		}
		gap.Aspects = append(gap.Aspects, AspectGap{Aspect: a, Target: target, State: st, Verdict: v, Minutes: minutes})
		gap.Minutes += minutes
	}
	if len(gap.Aspects) == 0 {
		gap.Status = StatusNoTarget
		return gap
	}
	gap.Status = gap.Aspects[0].Verdict.Status
	for _, a := range gap.Aspects[1:] {
		if a.Verdict.Status.AttentionRank() < gap.Status.AttentionRank() {
			gap.Status = a.Verdict.Status
		}
	}
	return gap
}

// transferCredit finds the best related knowledge for an aspect. Assessed
// knowledge outranks completed learning, which outranks a self-report, when the
// levels are equal.
//
// Credit never reaches the target, so some learning or checking always remains:
// related knowledge shortens the path, it does not finish it. A source with an
// open failed check is credited only below that failure.
func transferCredit(comp Competency, g Graph, skill taxonomy.ID, aspect Aspect, target Level) Credit {
	var best Credit
	bestRank := -1
	for _, t := range g.Transfers(skill) {
		if Aspect(t.Aspect) != aspect {
			continue
		}
		st := comp.State(t.From, aspect)
		for _, source := range []struct {
			level Level
			basis string
			rank  int
		}{{st.Supported, "assessed", 3}, {st.Completed, "completed", 2}, {st.Claimed, "self-reported", 1}} {
			level := min(source.level, Level(t.MaxLevel), target-1)
			if failed, ok := st.LowestFail(LevelProficient); ok {
				level = min(level, failed-1)
			}
			if level == LevelNone {
				continue
			}
			if level > best.Level || (level == best.Level && source.rank > bestRank) {
				best = Credit{Level: level, From: t.From, Basis: source.basis, Why: t.Why}
				bestRank = source.rank
			}
		}
	}
	return best
}

// resolveGroup decides how a group of alternatives is treated and records the
// route on each member.
func resolveGroup(number int, idx []int, reqs []ReqGap, chosen taxonomy.ID) GroupGap {
	slices.SortFunc(idx, func(a, b int) int {
		return cmp.Or(strings.Compare(reqs[a].Req.Name, reqs[b].Req.Name),
			strings.Compare(string(reqs[a].Req.Skill), string(reqs[b].Req.Skill)))
	})
	group := GroupGap{Number: number}
	for _, i := range idx {
		group.Members = append(group.Members, reqs[i].Req.Skill)
		group.Names = append(group.Names, reqs[i].Req.Name)
	}

	set := func(route Route, only ...int) {
		for _, i := range idx {
			if slices.Contains(only, i) {
				reqs[i].Route = route
			} else if route != RoutePending {
				reqs[i].Route = RouteNotNeeded
			} else {
				reqs[i].Route = RoutePending
			}
		}
	}

	var satisfied []int
	for _, i := range idx {
		if reqs[i].Status == StatusSupported {
			satisfied = append(satisfied, i)
		}
	}
	switch {
	case len(satisfied) > 0:
		set(RouteSatisfied, satisfied...)
		group.Route, group.Chosen = RouteSatisfied, reqs[satisfied[0]].Req.Skill
		group.Note = fmt.Sprintf("%s is already supported by a passed check, so nothing else in this group is needed.", reqs[satisfied[0]].Req.Name)
		return group
	case slices.Contains(group.Members, chosen):
		at := idx[slices.Index(group.Members, chosen)]
		set(RouteChosen, at)
		group.Route, group.Chosen = RouteChosen, chosen
		group.Note = fmt.Sprintf("You chose %s. The other alternatives are not needed.", reqs[at].Req.Name)
		return group
	}

	// Suggest a route only when one alternative needs clearly less work.
	cheapest := slices.MinFunc(idx, func(a, b int) int { return cmp.Compare(reqs[a].Minutes, reqs[b].Minutes) })
	unique := true
	for _, i := range idx {
		if i != cheapest && reqs[i].Minutes == reqs[cheapest].Minutes {
			unique = false
		}
	}
	if unique {
		set(RouteSuggested, cheapest)
		group.Route, group.Chosen = RouteSuggested, reqs[cheapest].Req.Skill
		// The comparison is of each skill's own estimate; prerequisites a route
		// brings are not included, and the note says so (audit finding G-06).
		group.Note = fmt.Sprintf("%s needs the least estimated work for the skill itself (%d min, not counting any prerequisites it brings). This is a suggestion; you can choose another alternative.",
			reqs[cheapest].Req.Name, reqs[cheapest].Minutes)
		return group
	}
	set(RoutePending)
	group.Route = RoutePending
	group.Note = "Several alternatives need about the same work, so none is chosen for you. Choose the one you prefer."
	return group
}
