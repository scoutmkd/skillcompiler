package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// ProfileInput is what the developer types about themselves.
type ProfileInput struct {
	Name        string
	Headline    string
	Experience  string
	Years       int
	WeeklyHours int
}

func (in ProfileInput) build() (learning.Profile, error) {
	p := learning.Profile{
		Name:          strings.TrimSpace(in.Name),
		Headline:      strings.TrimSpace(in.Headline),
		Experience:    strings.TrimSpace(strings.ReplaceAll(in.Experience, "\r\n", "\n")),
		Years:         in.Years,
		WeeklyMinutes: in.WeeklyHours * 60,
	}
	switch {
	case p.Name == "" || utf8.RuneCountInString(p.Name) > learning.MaxProfileNameRunes:
		return p, &InputError{fmt.Sprintf("Give a profile name of up to %d characters.", learning.MaxProfileNameRunes)}
	case utf8.RuneCountInString(p.Headline) > learning.MaxProfileHeadlineRunes:
		return p, &InputError{fmt.Sprintf("Keep the headline within %d characters.", learning.MaxProfileHeadlineRunes)}
	case utf8.RuneCountInString(p.Experience) > learning.MaxProfileExperienceRunes:
		return p, &InputError{fmt.Sprintf("Keep the experience within %d characters.", learning.MaxProfileExperienceRunes)}
	case in.Years < 0 || in.Years > learning.MaxYears:
		return p, &InputError{fmt.Sprintf("Years of experience must be from 0 to %d.", learning.MaxYears)}
	case in.WeeklyHours < 1 || p.WeeklyMinutes > learning.MaxWeeklyMinutes:
		return p, &InputError{"Weekly learning time must be from 1 to 80 hours."}
	}
	return p, nil
}

// CreateProfile validates and saves a profile.
func (s *Service) CreateProfile(ctx context.Context, in ProfileInput) (int64, error) {
	p, err := in.build()
	if err != nil {
		return 0, err
	}
	p.CreatedAt = time.Now()
	return s.store.CreateProfile(ctx, p)
}

// UpdateProfile changes the descriptive fields. Evidence is untouched.
func (s *Service) UpdateProfile(ctx context.Context, id int64, in ProfileInput) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	p, err := in.build()
	if err != nil {
		return err
	}
	p.ID, p.UpdatedAt = id, time.Now()
	return s.store.UpdateProfile(ctx, p)
}

// Profiles lists every profile.
func (s *Service) Profiles(ctx context.Context) ([]learning.Profile, error) {
	return s.store.Profiles(ctx)
}

// resolveSkill finds a skill by name or makes a custom one.
func (s *Service) resolveSkill(name string) (taxonomy.Skill, error) {
	name = strings.Join(strings.Fields(name), " ")
	if skill, ok := s.tax.Resolve(name); ok {
		return skill, nil
	}
	if utf8.RuneCountInString(name) <= 60 {
		if skill, ok := taxonomy.CustomSkill(name); ok {
			return skill, nil
		}
	}
	return taxonomy.Skill{}, &InputError{"Enter a skill name of up to 60 characters."}
}

// SetClaim records what the developer says they can do with a skill. It appends
// new self-reports only where the claim changed, and never touches assessment
// or completion records. Both aspects are written together or not at all.
func (s *Service) SetClaim(ctx context.Context, profileID int64, skillName string, concept, practice learning.Level) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	skill, err := s.resolveSkill(skillName)
	if err != nil {
		return err
	}
	return s.claim(ctx, profileID, skill, concept, practice)
}

func (s *Service) claim(ctx context.Context, profileID int64, skill taxonomy.Skill, concept, practice learning.Level) error {
	if !concept.Valid() || !practice.Valid() {
		return &InputError{"Choose a level for both concept and practice."}
	}
	comp, err := s.store.Competency(ctx, profileID)
	if err != nil {
		return err
	}
	var records []learning.Evidence
	for aspect, level := range map[learning.Aspect]learning.Level{learning.Concept: concept, learning.Practice: practice} {
		if comp.State(skill.ID, aspect).Claimed == level {
			continue
		}
		records = append(records, learning.Evidence{
			Profile: profileID, Skill: skill.ID, Name: skill.Name, Aspect: aspect,
			Kind: learning.SelfReport, Level: level, At: time.Now(),
		})
	}
	// A map has no order; sort so the log is written the same way every time.
	slices.SortFunc(records, func(a, b learning.Evidence) int { return strings.Compare(string(a.Aspect), string(b.Aspect)) })
	if len(records) == 0 {
		return nil
	}
	return s.store.AppendEvidenceBatch(ctx, records)
}

// ClearClaim withdraws a self-report by recording level none. Earlier records,
// including assessments, stay on file. Only skills already in the profile's log
// can be withdrawn.
func (s *Service) ClearClaim(ctx context.Context, profileID int64, id taxonomy.ID) error {
	s.mu.Lock() // every write that changes what a path is compiled from (M7 review R7)
	defer s.mu.Unlock()
	log, err := s.store.Evidence(ctx, profileID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(log, func(e learning.Evidence) bool { return e.Skill == id })
	if i < 0 {
		return &InputError{"That skill is not in your profile."}
	}
	skill, ok := s.tax.Lookup(id)
	if !ok {
		skill = taxonomy.Skill{ID: id, Name: log[i].Name, Custom: true}
	}
	return s.claim(ctx, profileID, skill, learning.LevelNone, learning.LevelNone)
}

// AspectRow is what the evidence says about one aspect of a skill. The facts
// stay separate: a claim is not support, and completed learning is not either.
type AspectRow struct {
	Aspect        learning.Aspect
	Claimed       learning.Level
	Supported     learning.Level
	Completed     learning.Level
	OpenFails     []learning.Level
	Inconclusive  []learning.Level
	Contradiction string
}

// SkillRow is one skill in a profile.
type SkillRow struct {
	Skill   taxonomy.ID
	Name    string
	Aspects []AspectRow
}

// HistoryRow is one record of the evidence log.
type HistoryRow struct {
	learning.Evidence
	Retracted bool
}

// ProfileView is everything shown on a profile page.
type ProfileView struct {
	Profile learning.Profile
	Skills  []SkillRow
	History []HistoryRow // newest first, including retracted records
	Goals   []learning.Goal
	Taken   []AttemptRow // assessments, newest first
}

// AttemptRow is one assessment in a profile's history.
type AttemptRow struct {
	learning.Attempt
	Title string // the probe set's title, when it is still in the bank
	Kind  string // how it was taken, in words
	Score string // the count, or why there is none
}

// Profile returns a profile with its skills, evidence log and goals.
func (s *Service) Profile(ctx context.Context, id int64) (ProfileView, error) {
	p, err := s.store.Profile(ctx, id)
	if err != nil {
		return ProfileView{}, err
	}
	log, err := s.store.Evidence(ctx, id)
	if err != nil {
		return ProfileView{}, err
	}
	goals, err := s.store.Goals(ctx, id)
	if err != nil {
		return ProfileView{}, err
	}
	view := ProfileView{Profile: p, Goals: goals, Skills: skillRows(learning.Fold(log), log)}
	attempts, err := s.store.Attempts(ctx, id)
	if err != nil {
		return ProfileView{}, err
	}
	for _, a := range attempts {
		row := AttemptRow{Attempt: a, Title: a.ProbeSet, Kind: "multiple choice", Score: fmt.Sprintf("%d of %d correct", a.Correct, a.Total)}
		if set, ok := s.bank.Set(a.ProbeSet); ok {
			row.Title = set.Title
		}
		if a.Format == learning.FormatRubric {
			row.Kind, row.Score = "written, AI-assisted", fmt.Sprintf("%d of %d points met", a.Correct, a.Total)
			if w, ok := s.bank.Written(a.ProbeSet); ok {
				row.Title = w.Title
			}
		}
		if a.Outcome == learning.OutcomeUnscored {
			row.Score = "nothing recorded about your level"
		}
		view.Taken = append(view.Taken, row)
	}

	retracted := learning.RetractedIDs(log)
	for _, e := range slices.Backward(log) {
		view.History = append(view.History, HistoryRow{Evidence: e, Retracted: retracted[e.ID]})
	}
	return view, nil
}

// skillRows lists the skills that have something to show, by name, with both
// aspects each.
func skillRows(comp learning.Competency, log []learning.Evidence) []SkillRow {
	names := map[taxonomy.ID]string{}
	for _, e := range log {
		names[e.Skill] = e.Name
	}
	shown := map[taxonomy.ID]bool{}
	for key, st := range comp {
		// A withdrawn claim leaves nothing to show.
		if st.BestKnown() > 0 || len(st.OpenFails()) > 0 || len(st.OpenInconclusive()) > 0 {
			shown[key.Skill] = true
		}
	}

	var rows []SkillRow
	for skill := range shown {
		row := SkillRow{Skill: skill, Name: names[skill]}
		for _, aspect := range learning.Aspects {
			st := comp.State(skill, aspect)
			a := AspectRow{
				Aspect: aspect, Claimed: st.Claimed, Supported: st.Supported, Completed: st.Completed,
				OpenFails: st.OpenFails(), Inconclusive: st.OpenInconclusive(),
			}
			if len(a.OpenFails) > 0 && st.Supported >= a.OpenFails[0] {
				a.Contradiction = fmt.Sprintf("A check at level %d failed although level %d was supported earlier. Both stay on record.", a.OpenFails[0], st.Supported)
			}
			row.Aspects = append(row.Aspects, a)
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b SkillRow) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(string(a.Skill), string(b.Skill))
	})
	return rows
}
