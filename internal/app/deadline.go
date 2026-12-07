package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/scoutmkd/skillcompiler/internal/learning"
)

// SetEstimatePolicy changes the range used around learning estimates. It is
// meant for start-up configuration, before the service handles requests.
func (s *Service) SetEstimatePolicy(p learning.Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	s.policy = p
	return nil
}

// DeadlineView is what the deadline page shows.
type DeadlineView struct {
	Goal    learning.Goal
	Profile learning.Profile
	Today   string

	Gate       string // why no projection can be shown, when it cannot
	PathSeq    int
	Projection learning.Projection
	Shown      bool // Projection is meaningful

	// Unblocking: the two availability changes, then requirement hypotheticals.
	Unblock   []learning.Unblocking
	Hypo      []learning.Hypothetical
	Unchanged []string
	Hint      string // when the unblocker is shown but has nothing to offer
	NeedsHelp bool   // mandatory work may not fit, so the unblocker is shown
}

// SetDeadline stores, changes or clears (empty) a goal's preparation deadline.
// Past dates are accepted and reported as expired; text that is not a date, or a
// date more than ten years away, is refused. It never changes the path.
func (s *Service) SetDeadline(ctx context.Context, goalID int64, date string, now time.Time) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	if _, err := learning.CapacityFor(now, date, 0); err != nil {
		switch {
		case errors.Is(err, learning.ErrBadDeadline):
			return &InputError{"Enter the deadline as a date, or leave it empty to clear it."}
		case errors.Is(err, learning.ErrDeadlineTooFar):
			return &InputError{"That date is more than ten years away. Choose a nearer one."}
		}
		return err
	}
	return s.store.SetDeadline(ctx, goalID, date)
}

// Deadline projects the goal's current saved path over the time before its
// deadline. today is supplied by the caller; nothing here reads the clock.
//
// The projection needs a saved path that matches the current requirements and
// evidence. When it does not, no numbers are shown, so that a stale or missing
// path is never presented as the plan.
func (s *Service) Deadline(ctx context.Context, goalID int64, today time.Time) (DeadlineView, error) {
	in, err := s.inputs(ctx, goalID)
	if err != nil {
		return DeadlineView{}, err
	}
	v := DeadlineView{Goal: in.goal, Profile: in.profile, Today: today.Format(learning.DateLayout)}

	if ok, why := ready(in.goal); !ok {
		v.Gate = why
		return v, nil
	}
	latest, have, err := s.store.LatestPlan(ctx, goalID)
	if err != nil {
		return DeadlineView{}, err
	}
	if !have {
		v.Gate = "There is no saved path yet. Open your learning path and compile it first."
		return v, nil
	}
	plan, _, err := s.compile(ctx, in)
	if err != nil {
		return DeadlineView{}, err
	}
	if plan.Hash() != latest.Hash {
		v.Gate = "Your path is out of date: requirements, claims or evidence changed since it was saved. Recalculate it first, so the deadline numbers describe the path you will follow."
		return v, nil
	}

	capacity, err := learning.CapacityFor(today, in.goal.Deadline, in.profile.WeeklyMinutes)
	if err != nil {
		v.Gate = "The saved deadline or weekly time cannot be used: " + err.Error() + "."
		return v, nil
	}
	comp := learning.Fold(in.log)
	base := learning.Inputs{Capacity: capacity, Policy: s.policy, NoAssessment: s.cannotClose(comp)}
	base.Plan = latest.Plan
	v.PathSeq, v.Projection, v.Shown = latest.Seq, learning.Project(base), true

	pr := v.Projection
	if capacity.State == learning.NoDeadline || len(pr.Pending) > 0 || pr.Mandatory.High <= capacity.Minutes {
		return v, nil
	}
	v.NeedsHelp = true
	if pr.Mandatory.Base > capacity.Minutes {
		v.Unblock = append(v.Unblock, learning.Unblock(today, capacity, pr.Mandatory.Base, "baseline"))
	}
	v.Unblock = append(v.Unblock, learning.Unblock(today, capacity, pr.Mandatory.High, "upper"))

	reqs, choices, err := s.requirements(ctx, goalID)
	if err != nil {
		return DeadlineView{}, err
	}
	if v.Hypo, v.Unchanged, err = learning.Hypotheticals(reqs, comp, s.tax, choices, base); err != nil {
		return DeadlineView{}, &CompileError{Err: fmt.Errorf("simulate requirement changes: %w", err)}
	}
	return v, nil
}

// cannotClose reports, for one developer, a check that no assessment can close
// any more (audit finding G-04): none is curated for its level, or each one has
// been taken already (a repeat is recorded but does not count), counting written
// ones only when a model is configured to read them.
func (s *Service) cannotClose(comp learning.Competency) func(learning.Step) bool {
	return func(step learning.Step) bool {
		st := comp.State(step.Skill, step.Aspect)
		for _, set := range s.bank.For(step.Skill, step.Aspect, step.Target) {
			if !st.Attempted(set.ID) {
				return false
			}
		}
		if s.eval != nil {
			for _, set := range s.bank.WrittenFor(step.Skill, step.Aspect, step.Target) {
				if !st.Attempted(set.ID) {
					return false
				}
			}
		}
		return true
	}
}

// noAssessment reports a check that no curated assessment, keyed or written,
// can close. The simulator uses it: its developers are synthetic and have taken
// nothing, and its results must not depend on whether a key is configured.
func (s *Service) noAssessment(step learning.Step) bool {
	return len(s.bank.For(step.Skill, step.Aspect, step.Target)) == 0 &&
		len(s.bank.WrittenFor(step.Skill, step.Aspect, step.Target)) == 0
}
