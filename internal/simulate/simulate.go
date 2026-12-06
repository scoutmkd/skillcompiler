// Package simulate runs one fictional project brief against a few fictional
// developer profiles with the real engine: Fold, Analyse, the planner and the
// deadline projection. It has no scoring of its own, no storage and no clock.
//
// Everything here is synthetic. The fixtures are embedded, nothing is read from
// or written to a database, and no real profile can reach this package.
package simulate

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/scoutmkd/skillcompiler/internal/learning"
	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

//go:embed fixtures.json
var fixtureJSON []byte

// SyntheticMark labels every fixture record, so it can never be mistaken for a
// real assessment or a real person.
const SyntheticMark = "synthetic"

// Errors a caller can tell apart.
var (
	ErrFixture       = errors.New("invalid simulation fixtures")
	ErrUnknownChange = errors.New("that requirement cannot be changed in the simulation")
)

// Fixtures is the whole scenario.
type Fixtures struct {
	AsOf     string    `json:"as_of"` // the fixed "today", so results are reproducible
	Brief    Brief     `json:"brief"`
	Profiles []Profile `json:"profiles"`
}

// Brief is one confirmed project brief.
type Brief struct {
	Client       string     `json:"client"`
	Title        string     `json:"title"`
	Start        string     `json:"start"`
	Requirements []BriefReq `json:"requirements"`
}

// BriefReq is one requirement as the client wrote it.
type BriefReq struct {
	Skill      string `json:"skill"`
	Concept    int    `json:"concept"`
	Practice   int    `json:"practice"`
	Importance string `json:"importance"`
	AltGroup   int    `json:"alt_group"`
	Why        string `json:"why"`
	Negotiable bool   `json:"negotiable"` // the client's own note says it is open to discussion
}

// Profile is a fictional developer.
type Profile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Background  string `json:"background"`
	Years       int    `json:"years"`
	WeeklyHours int    `json:"weekly_hours"`
	Evidence    []Fact `json:"evidence"`
}

// Fact is one synthetic evidence record. Only claims, passed checks and
// completed activities are allowed: no failures, retractions or raw answers.
type Fact struct {
	Skill  string `json:"skill"`
	Aspect string `json:"aspect"`
	Kind   string `json:"kind"`
	Level  int    `json:"level"`
}

// Load reads the embedded fixtures.
func Load() (Fixtures, error) {
	var fx Fixtures
	dec := json.NewDecoder(bytes.NewReader(fixtureJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fx); err != nil {
		return Fixtures{}, fmt.Errorf("%w: %w", ErrFixture, err)
	}
	return fx, nil
}

// Taxonomy is what the simulation needs from the skill graph.
type Taxonomy interface {
	learning.PlanGraph
	Resolve(name string) (taxonomy.Skill, bool)
}

// Engine carries the engine settings shared with the real application.
type Engine struct {
	Tax          Taxonomy
	Policy       learning.Policy
	NoAssessment func(learning.Step) bool
}

// Requirement is a brief requirement as shown.
type Requirement struct {
	Key        string // the unit key when it can be changed, else empty
	Name       string
	Concept    learning.Level
	Practice   learning.Level
	Importance learning.Importance
	Why        string
	Changeable bool // a mandatory unit the simulation can make desirable
	Relaxed    bool // currently made desirable in the simulation
	Negotiable bool // the client marked it open to discussion; others are neutral arithmetic only
}

// Competence is one thing a profile's evidence says, with where it comes from.
type Competence struct {
	Name   string
	Aspect learning.Aspect
	Level  learning.Level
	Basis  string
}

// Coverage is how one requirement stands for one profile.
type Coverage struct {
	Name      string
	Mandatory bool
	Needs     string
	Standing  string
	Transfer  string // a plain description of related knowledge, when it applies
	Minutes   int
}

// Card is everything shown about one profile.
type Card struct {
	Profile      Profile
	Competencies []Competence
	Coverage     []Coverage
	Before       learning.Projection
	After        *learning.Projection // set when requirements are hypothetically changed
	Steps        int
}

// Result is a full simulation.
type Result struct {
	Fixtures     Fixtures
	Requirements []Requirement
	Relaxed      []string // unit keys made desirable
	Cards        []Card
	Limits       []string
}

// Limits states what the simulation is and is not.
var Limits = []string{
	"All profiles, evidence and the project are fictional and written for this demonstration. Assessment results shown are synthetic fixtures, not real checks.",
	"Effort figures come from one rough table of minutes per level. The lower and upper figures are an illustrative range, not a statistical interval.",
	"Related knowledge only shortens learning and is capped at level 1; it is never proof of the skill.",
	"This compares preparation scenarios. It is not a suitability score, a ranking or a hiring recommendation, and learning effort has not been shown to predict how someone performs.",
	"Requirement changes here are hypothetical. Nothing is saved, and the project brief is unchanged.",
}

// Run evaluates every profile against the brief. relax lists the unit keys of
// mandatory requirements to treat as desirable, hypothetically.
func Run(eng Engine, fx Fixtures, relax []string) (Result, error) {
	reqs, err := fx.Brief.requirements(eng.Tax)
	if err != nil {
		return Result{}, err
	}
	asOf, err := learning.ParseDeadline(fx.AsOf)
	if err != nil {
		return Result{}, fmt.Errorf("%w: as_of: %w", ErrFixture, err)
	}
	units := learning.MandatoryUnits(reqs)
	for _, k := range relax {
		if !slices.ContainsFunc(units, func(u learning.Unit) bool { return u.Key == k }) {
			return Result{}, ErrUnknownChange
		}
	}
	relax = slices.Compact(slices.Sorted(slices.Values(relax)))
	changed := learning.Relax(reqs, relax...)

	res := Result{Fixtures: fx, Relaxed: relax, Limits: Limits}
	why := map[taxonomy.ID]BriefReq{}
	for _, br := range fx.Brief.Requirements {
		if sk, ok := eng.Tax.Resolve(br.Skill); ok {
			why[sk.ID] = br
		}
	}
	// A member of an alternative group changes with its whole group (review R10).
	known := map[string]bool{}
	for _, u := range units {
		known[u.Key] = true
	}
	for _, r := range reqs {
		row := Requirement{Name: r.Name, Concept: r.Concept, Practice: r.Practice, Importance: r.Importance, Why: why[r.Skill].Why, Negotiable: why[r.Skill].Negotiable}
		k := "req:" + string(r.Skill)
		if g := fmt.Sprintf("group:%d", r.AltGroup); r.AltGroup > 0 && known[g] {
			k = g
		}
		if known[k] {
			row.Key, row.Changeable, row.Relaxed = k, true, slices.Contains(relax, k)
		}
		res.Requirements = append(res.Requirements, row)
	}

	for _, p := range fx.Profiles {
		facts, err := p.evidence(eng.Tax)
		if err != nil {
			return Result{}, err
		}
		comp := learning.Fold(facts)
		capacity, err := learning.CapacityFor(asOf, fx.Brief.Start, p.WeeklyHours*60)
		if err != nil {
			return Result{}, fmt.Errorf("%w: %s: %w", ErrFixture, p.ID, err)
		}
		project := func(rs []learning.Requirement) (learning.Projection, learning.Plan, learning.Analysis, error) {
			plan, an, err := learning.PlanFor(rs, comp, eng.Tax, nil)
			if err != nil {
				return learning.Projection{}, plan, an, err
			}
			return learning.Project(learning.Inputs{Plan: plan, Capacity: capacity, Policy: eng.Policy, NoAssessment: eng.NoAssessment}), plan, an, nil
		}
		before, plan, an, err := project(reqs)
		if err != nil {
			return Result{}, fmt.Errorf("compile %s: %w", p.ID, err)
		}
		card := Card{Profile: p, Competencies: competencies(comp, eng.Tax, p), Coverage: coverage(an, eng.Tax), Before: before, Steps: len(plan.Steps)}
		if len(relax) > 0 {
			after, _, _, err := project(changed)
			if err != nil {
				return Result{}, fmt.Errorf("compile %s with changes: %w", p.ID, err)
			}
			card.After = &after
		}
		res.Cards = append(res.Cards, card)
	}
	slices.SortFunc(res.Cards, func(a, b Card) int { return cmp.Compare(a.Profile.Name, b.Profile.Name) })
	return res, nil
}

// requirements validates the brief and converts it, reusing the domain type.
func (b Brief) requirements(tax Taxonomy) ([]learning.Requirement, error) {
	if strings.TrimSpace(b.Title) == "" || len(b.Requirements) == 0 {
		return nil, fmt.Errorf("%w: the brief needs a title and requirements", ErrFixture)
	}
	var out []learning.Requirement
	seen := map[taxonomy.ID]bool{}
	for _, r := range b.Requirements {
		skill, ok := tax.Resolve(r.Skill)
		imp := learning.Importance(r.Importance)
		switch {
		case !ok:
			return nil, fmt.Errorf("%w: unknown skill %q", ErrFixture, r.Skill)
		case seen[skill.ID]:
			return nil, fmt.Errorf("%w: %s appears twice", ErrFixture, skill.Name)
		case !learning.Level(r.Concept).Valid() || !learning.Level(r.Practice).Valid():
			return nil, fmt.Errorf("%w: %s has a level out of range", ErrFixture, skill.Name)
		case imp != learning.Must && imp != learning.Nice && imp != learning.NotRequired:
			return nil, fmt.Errorf("%w: %s has importance %q", ErrFixture, skill.Name, r.Importance)
		case imp != learning.NotRequired && r.Concept == 0 && r.Practice == 0:
			return nil, fmt.Errorf("%w: %s asks for no level", ErrFixture, skill.Name)
		case r.AltGroup < 0 || r.AltGroup > learning.MaxAltGroup:
			return nil, fmt.Errorf("%w: %s has a bad alternative group", ErrFixture, skill.Name)
		}
		seen[skill.ID] = true
		out = append(out, learning.Requirement{
			Skill: skill.ID, Name: skill.Name, Concept: learning.Level(r.Concept), Practice: learning.Level(r.Practice),
			Importance: imp, Origin: learning.Manual, AltGroup: r.AltGroup,
		})
	}
	return out, nil
}

// evidence turns the synthetic facts into evidence records, validated like real
// ones and marked as synthetic. Failures and retractions are not accepted.
func (p Profile) evidence(tax Taxonomy) ([]learning.Evidence, error) {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" || p.WeeklyHours < 1 {
		return nil, fmt.Errorf("%w: a profile needs an id, a name and weekly hours", ErrFixture)
	}
	var out []learning.Evidence
	for i, f := range p.Evidence {
		skill, ok := tax.Resolve(f.Skill)
		if !ok {
			return nil, fmt.Errorf("%w: %s: unknown skill %q", ErrFixture, p.ID, f.Skill)
		}
		kind := learning.EvidenceKind(f.Kind)
		if kind != learning.SelfReport && kind != learning.Pass && kind != learning.Completion {
			return nil, fmt.Errorf("%w: %s: evidence kind %q is not allowed", ErrFixture, p.ID, f.Kind)
		}
		e := learning.Evidence{
			ID: int64(i + 1), Profile: 0, Skill: skill.ID, Name: skill.Name, Aspect: learning.Aspect(f.Aspect),
			Kind: kind, Level: learning.Level(f.Level), Note: "Synthetic fixture",
		}
		if kind == learning.Pass {
			e.Ref = fmt.Sprintf("%s:%s:%s:%s", SyntheticMark, p.ID, skill.ID, f.Aspect)
		}
		if err := e.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrFixture, p.ID, err)
		}
		out = append(out, e)
	}
	return out, nil
}

// competencies lists, per skill the evidence mentions, what it says and its basis.
func competencies(comp learning.Competency, tax Taxonomy, p Profile) []Competence {
	var out []Competence
	seen := map[learning.Key]bool{}
	for _, f := range p.Evidence {
		skill, ok := tax.Resolve(f.Skill)
		if !ok {
			continue
		}
		k := learning.Key{Skill: skill.ID, Aspect: learning.Aspect(f.Aspect)}
		if seen[k] {
			continue
		}
		seen[k] = true
		st := comp.State(k.Skill, k.Aspect)
		add := func(level learning.Level, basis string) {
			if level > 0 {
				out = append(out, Competence{Name: skill.Name, Aspect: k.Aspect, Level: level, Basis: basis})
			}
		}
		add(st.Supported, "Passed a check (synthetic fixture)")
		add(st.Completed, "Finished a learning activity (synthetic fixture), not assessed")
		add(st.Claimed, "Claimed, not assessed")
	}
	slices.SortFunc(out, func(a, b Competence) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(string(a.Aspect), string(b.Aspect)), cmp.Compare(b.Level, a.Level))
	})
	return out
}

var standing = map[learning.Status]string{
	learning.StatusSupported:    "supported by a check (synthetic)",
	learning.StatusCompleted:    "learning finished, not assessed",
	learning.StatusSelfReported: "claimed, not assessed",
	learning.StatusTransferable: "related knowledge only",
	learning.StatusPartial:      "partly covered",
	learning.StatusMissing:      "no evidence yet",
}

// coverage describes each requirement that produces work or is a wish, in the
// analysis order. Failure-related statuses cannot occur with these fixtures and
// are described neutrally rather than with a private history.
func coverage(an learning.Analysis, tax Taxonomy) []Coverage {
	var out []Coverage
	for _, g := range an.Reqs {
		if g.Role != learning.RoleRequired && g.Role != learning.RoleDesirable {
			continue
		}
		c := Coverage{Name: g.Req.Name, Mandatory: g.Must, Minutes: g.Minutes}
		var needs, stands, notes []string
		for _, a := range g.Aspects {
			if a.Target == learning.LevelNone {
				continue
			}
			needs = append(needs, fmt.Sprintf("%s %d", a.Aspect, int(a.Target)))
			stands = append(stands, fmt.Sprintf("%s: %s", a.Aspect, standingFor(a.Verdict.Status)))
			if a.Verdict.Status == learning.StatusTransferable {
				cr := a.Verdict.Credit
				if s, ok := tax.Lookup(cr.From); ok {
					cr.Name = s.Name
				}
				notes = append(notes, fmt.Sprintf("%s: %s knowledge of %s lets learning start at level %d. %s This is a starting point, not proof of %s.", a.Aspect, cr.Basis, cr.Name, int(cr.Level), cr.Why, g.Req.Name))
			}
		}
		c.Needs = strings.Join(needs, ", ")
		c.Standing = strings.Join(stands, "; ")
		c.Transfer = strings.Join(notes, " ")
		out = append(out, c)
	}
	return out
}

func standingFor(s learning.Status) string {
	if t, ok := standing[s]; ok {
		return t
	}
	return "not yet shown"
}
