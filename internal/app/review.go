package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/store"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Section groups requirements by what the developer has decided about them.
type Section struct {
	Role  learning.Role
	Title string
	Help  string
	Items []store.Requirement
}

var sectionInfo = []struct {
	role        learning.Role
	title, help string
}{
	{learning.RoleRequired, "Required", "Mandatory for this goal. These drive the path first."},
	{learning.RoleDesirable, "Nice to have", "Wanted but not essential. These come after the required items."},
	{learning.RoleUndecided, "Needs your decision", "Unconfirmed proposals. Nothing here counts until you decide."},
	{learning.RoleExcluded, "Not required", "Mentioned, but not needed. These never produce learning."},
}

// GoalView is a goal with its requirements, ready for review.
type GoalView struct {
	Goal         learning.Goal
	Profile      learning.Profile
	Requirements []store.Requirement
	Sections     []Section
	Undecided    int
	Groups       map[int][]string // alternative group number to member names
	MixedGroups  []int            // groups with both required and nice-to-have members
	Blocker      string           // why the requirements cannot be confirmed yet, if so
}

// Goal returns one goal with its requirements, grouped for review.
func (s *Service) Goal(ctx context.Context, id int64) (GoalView, error) {
	g, err := s.store.Goal(ctx, id)
	if err != nil {
		return GoalView{}, err
	}
	p, err := s.store.Profile(ctx, g.ProfileID)
	if err != nil {
		return GoalView{}, err
	}
	reqs, err := s.store.Requirements(ctx, id)
	if err != nil {
		return GoalView{}, err
	}
	slices.SortFunc(reqs, func(a, b store.Requirement) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(string(a.Skill), string(b.Skill)))
	})

	v := GoalView{Goal: g, Profile: p, Requirements: reqs, Groups: map[int][]string{}}
	needed, untargeted := 0, 0
	for _, r := range reqs {
		if role := learning.RoleOf(r.Importance); (role == learning.RoleRequired || role == learning.RoleDesirable) &&
			r.Concept == learning.LevelNone && r.Practice == learning.LevelNone {
			untargeted++
		}
	}
	for _, info := range sectionInfo {
		sec := Section{Role: info.role, Title: info.title, Help: info.help}
		for _, r := range reqs {
			if learning.RoleOf(r.Importance) == info.role {
				sec.Items = append(sec.Items, r)
			}
		}
		if info.role == learning.RoleUndecided {
			v.Undecided = len(sec.Items)
		}
		if info.role == learning.RoleRequired || info.role == learning.RoleDesirable {
			needed += len(sec.Items)
		}
		v.Sections = append(v.Sections, sec)
	}
	roles := map[int]map[learning.Role]bool{}
	for _, r := range reqs {
		if r.AltGroup > 0 {
			v.Groups[r.AltGroup] = append(v.Groups[r.AltGroup], r.Name)
			if roles[r.AltGroup] == nil {
				roles[r.AltGroup] = map[learning.Role]bool{}
			}
			roles[r.AltGroup][learning.RoleOf(r.Importance)] = true
		}
	}
	for n, rs := range roles {
		if rs[learning.RoleRequired] && rs[learning.RoleDesirable] {
			v.MixedGroups = append(v.MixedGroups, n)
		}
	}
	slices.Sort(v.MixedGroups)
	switch {
	case v.Undecided > 0:
		v.Blocker = fmt.Sprintf("%d requirement(s) still need your decision.", v.Undecided)
	case needed == 0:
		v.Blocker = "Mark at least one requirement as required or nice to have."
	case untargeted > 0:
		v.Blocker = noTarget
	}
	return v, nil
}

const noTarget = "A required or nice-to-have requirement has level 0 for both understanding and practice, so it would add no work. Give it a level, or mark it not required."

// GoalRow is a goal with the name of the profile it belongs to.
type GoalRow struct {
	learning.Goal
	ProfileName string
	PathSeq     int // latest saved path version, 0 when none
}

// Goals lists goals of all profiles, newest first.
func (s *Service) Goals(ctx context.Context) ([]GoalRow, error) {
	goals, err := s.store.Goals(ctx, 0)
	if err != nil {
		return nil, err
	}
	profiles, err := s.store.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, p := range profiles {
		names[p.ID] = p.Name
	}
	rows := make([]GoalRow, len(goals))
	for i, g := range goals {
		rows[i] = GoalRow{Goal: g, ProfileName: names[g.ProfileID]}
		if rows[i].PathSeq, err = s.PathVersion(ctx, g.ID); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// PathVersion returns the number of the goal's latest saved path, or 0 if none
// is saved. It is read-only and used for navigation.
func (s *Service) PathVersion(ctx context.Context, goalID int64) (int, error) {
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil || !have {
		return 0, err
	}
	return latest.Seq, nil
}

// ConfirmRequirements records that the developer reviewed the requirements.
func (s *Service) ConfirmRequirements(ctx context.Context, goalID int64) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	err := s.store.ConfirmRequirements(ctx, goalID)
	switch {
	case errors.Is(err, store.ErrUndecided):
		return &InputError{"Some requirements are still unconfirmed. Decide whether each is required, nice to have or not required first."}
	case errors.Is(err, store.ErrNoneNeeded):
		return &InputError{"Mark at least one requirement as required or nice to have first."}
	case errors.Is(err, store.ErrNoTarget):
		return &InputError{noTarget}
	}
	return err
}

// GapView compares the confirmed requirements of a goal with the profile.
type GapView struct {
	Goal     learning.Goal
	Profile  learning.Profile
	Analysis learning.Analysis
	Ready    bool // false until the requirements have been confirmed once
}

// Gaps analyses a goal against its own profile's evidence. Before the first
// confirmation it returns no analysis. After later edits it analyses the
// current requirements and the page says the confirmation is out of date.
func (s *Service) Gaps(ctx context.Context, goalID int64) (GapView, error) {
	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return GapView{}, err
	}
	p, err := s.store.Profile(ctx, g.ProfileID)
	if err != nil {
		return GapView{}, err
	}
	view := GapView{Goal: g, Profile: p}
	if !g.Confirmed {
		return view, nil
	}
	an, err := s.analyse(ctx, g)
	if err != nil {
		return GapView{}, err
	}
	view.Analysis, view.Ready = an, true
	return view, nil
}

func (s *Service) analyse(ctx context.Context, g learning.Goal) (learning.Analysis, error) {
	reqs, err := s.store.Requirements(ctx, g.ID)
	if err != nil {
		return learning.Analysis{}, err
	}
	comp, err := s.store.Competency(ctx, g.ProfileID)
	if err != nil {
		return learning.Analysis{}, err
	}
	choices, err := s.store.AltChoices(ctx, g.ID)
	if err != nil {
		return learning.Analysis{}, err
	}
	domain := make([]learning.Requirement, len(reqs))
	for i, r := range reqs {
		domain[i] = r.Requirement
	}
	return learning.Analyse(domain, comp, s.tax, choices), nil
}

// ChooseRoute records which alternative of a group the developer prefers.
func (s *Service) ChooseRoute(ctx context.Context, goalID int64, group int, skill taxonomy.ID) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	g, err := s.store.Goal(ctx, goalID)
	if err != nil {
		return err
	}
	an, err := s.analyse(ctx, g)
	if err != nil {
		return err
	}
	for _, grp := range an.Groups {
		if grp.Number == group && slices.Contains(grp.Members, skill) {
			return s.store.SetAltChoice(ctx, goalID, group, skill)
		}
	}
	return &InputError{"Choose one of the alternatives listed for that group."}
}
