// Package taxonomy holds the skill graph and the typed overlay on top of it.
//
// The supplied graph's parent_id describes hierarchy only. Learning
// prerequisites come exclusively from the overlay.
package taxonomy

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

//go:embed overlay.json
var overlayJSON []byte

// ID identifies a skill: "px:75" comes from the supplied graph, "x:name" is custom.
type ID string

// Skill is one node of the graph.
type Skill struct {
	ID     ID
	Name   string
	Parent ID // empty for a root; hierarchy, never a prerequisite
	Custom bool
}

// Prerequisite says Skill needs Requires at Level first.
type Prerequisite struct {
	Skill    ID     `json:"skill"`
	Requires ID     `json:"requires"`
	Level    int    `json:"level"`
	Why      string `json:"why"`
}

// Transfer says knowledge of From carries over to To for one aspect, up to
// MaxLevel. It shortens the learning needed; it never counts as assessed
// proficiency.
type Transfer struct {
	From     ID     `json:"from"`
	To       ID     `json:"to"`
	Aspect   string `json:"aspect"` // "concept" or "practice"
	MaxLevel int    `json:"max_level"`
	Why      string `json:"why"`
}

// Effort scales the estimated learning time of one skill. Percent is relative
// to the default of 100.
type Effort struct {
	Skill   ID  `json:"skill"`
	Percent int `json:"percent"`
}

// Activity is a curated, concrete learning activity for reaching a level of a
// skill aspect. It contains no links: resources change, and an unchecked link
// would be an unsupported claim.
type Activity struct {
	Skill       ID     `json:"skill"`
	Aspect      string `json:"aspect"`
	Level       int    `json:"level"`
	Activity    string `json:"activity"`
	Outcome     string `json:"outcome"`
	Demonstrate string `json:"demonstrate"`
}

type alias struct {
	Skill         ID       `json:"skill"`
	Names         []string `json:"names"`
	CaseSensitive bool     `json:"caseSensitive"`
}

type overlay struct {
	Version int `json:"version"`
	Skills  []struct {
		ID   ID     `json:"id"`
		Name string `json:"name"`
	} `json:"skills"`
	Aliases       []alias        `json:"aliases"`
	Prerequisites []Prerequisite `json:"prerequisites"`
	Transfers     []Transfer     `json:"transfers"`
	Effort        []Effort       `json:"effort"`
	Activities    []Activity     `json:"activities"`
}

// Taxonomy is the loaded graph. It is read-only after Load and safe to share
// between goroutines.
type Taxonomy struct {
	skills        []Skill // sorted by name
	byID          map[ID]Skill
	byName        map[string]ID // lower-cased name or alias
	terms         []term        // longest first, used by Mentions
	prerequisites []Prerequisite
	needs         map[ID][]Prerequisite // by dependent skill, sorted
	transfers     map[ID][]Transfer     // by target skill, sorted
	effort        map[ID]int
	activities    map[activityKey]Activity
}

type activityKey struct {
	skill  ID
	aspect string
	level  int
}

// Load parses the supplied graph together with the built-in overlay.
func Load(skillsJSON []byte) (*Taxonomy, error) {
	return load(skillsJSON, overlayJSON)
}

func load(skillsJSON, overlayData []byte) (*Taxonomy, error) {
	var raw []struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		ParentID *int   `json:"parent_id"` // pointer so null differs from 0
	}
	if err := json.Unmarshal(skillsJSON, &raw); err != nil {
		return nil, fmt.Errorf("parse skill graph: %w", err)
	}

	var extra overlay
	dec := json.NewDecoder(bytes.NewReader(overlayData))
	dec.DisallowUnknownFields() // a typo in the overlay must fail loudly
	if err := dec.Decode(&extra); err != nil {
		return nil, fmt.Errorf("parse overlay: %w", err)
	}

	t := &Taxonomy{byID: map[ID]Skill{}, byName: map[string]ID{}}
	for _, r := range raw {
		s := Skill{ID: pxID(r.ID), Name: r.Name}
		if r.ParentID != nil {
			s.Parent = pxID(*r.ParentID)
		}
		if err := t.add(s); err != nil {
			return nil, err
		}
	}
	for _, s := range t.byID {
		if _, ok := t.byID[s.Parent]; s.Parent != "" && !ok {
			return nil, fmt.Errorf("skill %s: unknown parent %s", s.ID, s.Parent)
		}
	}
	for _, s := range extra.Skills {
		if !strings.HasPrefix(string(s.ID), "x:") {
			return nil, fmt.Errorf("overlay skill %q: id must use the x prefix", s.ID)
		}
		if err := t.add(Skill{ID: s.ID, Name: s.Name, Custom: true}); err != nil {
			return nil, err
		}
	}

	for _, s := range t.byID {
		t.skills = append(t.skills, s)
		t.terms = append(t.terms, newTerm(s.ID, s.Name, false))
	}
	slices.SortFunc(t.skills, func(a, b Skill) int { return strings.Compare(a.Name, b.Name) })

	for _, a := range extra.Aliases {
		if _, ok := t.byID[a.Skill]; !ok {
			return nil, fmt.Errorf("alias for unknown skill %s", a.Skill)
		}
		for _, name := range a.Names {
			key := strings.ToLower(name)
			if other, ok := t.byName[key]; ok && other != a.Skill {
				return nil, fmt.Errorf("alias %q is used by both %s and %s", name, other, a.Skill)
			}
			t.byName[key] = a.Skill
			t.terms = append(t.terms, newTerm(a.Skill, name, a.CaseSensitive))
		}
	}
	sortTerms(t.terms)

	if err := t.checkPrerequisites(extra.Prerequisites); err != nil {
		return nil, err
	}
	t.prerequisites = extra.Prerequisites
	t.needs = map[ID][]Prerequisite{}
	for _, p := range extra.Prerequisites {
		t.needs[p.Skill] = append(t.needs[p.Skill], p)
	}
	for _, list := range t.needs {
		slices.SortFunc(list, func(a, b Prerequisite) int { return strings.Compare(string(a.Requires), string(b.Requires)) })
	}
	if err := t.loadTransfersAndEffort(extra); err != nil {
		return nil, err
	}
	if err := t.loadActivities(extra.Activities); err != nil {
		return nil, err
	}
	return t, nil
}

func (t *Taxonomy) loadTransfersAndEffort(extra overlay) error {
	t.transfers = map[ID][]Transfer{}
	for _, tr := range extra.Transfers {
		_, okFrom := t.byID[tr.From]
		_, okTo := t.byID[tr.To]
		switch {
		case !okFrom || !okTo:
			return fmt.Errorf("transfer %s to %s: unknown skill", tr.From, tr.To)
		case tr.From == tr.To:
			return fmt.Errorf("transfer %s to itself", tr.From)
		case tr.Aspect != "concept" && tr.Aspect != "practice":
			return fmt.Errorf("transfer %s to %s: unknown aspect %q", tr.From, tr.To, tr.Aspect)
		case tr.MaxLevel < 1 || tr.MaxLevel > 3:
			return fmt.Errorf("transfer %s to %s: level %d out of range", tr.From, tr.To, tr.MaxLevel)
		}
		t.transfers[tr.To] = append(t.transfers[tr.To], tr)
	}
	for _, list := range t.transfers {
		slices.SortFunc(list, func(a, b Transfer) int {
			return strings.Compare(string(a.From)+a.Aspect, string(b.From)+b.Aspect)
		})
	}

	t.effort = map[ID]int{}
	for _, e := range extra.Effort {
		if _, ok := t.byID[e.Skill]; !ok {
			return fmt.Errorf("effort for unknown skill %s", e.Skill)
		}
		if _, dup := t.effort[e.Skill]; dup {
			return fmt.Errorf("effort for %s is listed twice", e.Skill)
		}
		if e.Percent < 50 || e.Percent > 300 {
			return fmt.Errorf("effort for %s: %d%% is outside 50 to 300", e.Skill, e.Percent)
		}
		t.effort[e.Skill] = e.Percent
	}
	return nil
}

const maxActivityRunes = 500

func (t *Taxonomy) loadActivities(list []Activity) error {
	t.activities = map[activityKey]Activity{}
	for _, a := range list {
		key := activityKey{a.Skill, a.Aspect, a.Level}
		if _, ok := t.byID[a.Skill]; !ok {
			return fmt.Errorf("activity for unknown skill %s", a.Skill)
		}
		switch {
		case a.Aspect != "concept" && a.Aspect != "practice":
			return fmt.Errorf("activity for %s: unknown aspect %q", a.Skill, a.Aspect)
		case a.Level < 1 || a.Level > 3:
			return fmt.Errorf("activity for %s: level %d out of range", a.Skill, a.Level)
		case a.Activity == "" || a.Outcome == "" || a.Demonstrate == "":
			return fmt.Errorf("activity for %s %s %d: every text field is required", a.Skill, a.Aspect, a.Level)
		}
		for _, text := range []string{a.Activity, a.Outcome, a.Demonstrate} {
			if len([]rune(text)) > maxActivityRunes {
				return fmt.Errorf("activity for %s %s %d: text longer than %d characters", a.Skill, a.Aspect, a.Level, maxActivityRunes)
			}
			if lower := strings.ToLower(text); strings.Contains(lower, "http://") || strings.Contains(lower, "https://") || strings.Contains(lower, "www.") {
				return fmt.Errorf("activity for %s %s %d: links are not allowed", a.Skill, a.Aspect, a.Level)
			}
		}
		if _, dup := t.activities[key]; dup {
			return fmt.Errorf("activity for %s %s %d is listed twice", a.Skill, a.Aspect, a.Level)
		}
		t.activities[key] = a
	}
	return nil
}

// Activity returns the curated activity for reaching a level, if there is one.
func (t *Taxonomy) Activity(skill ID, aspect string, level int) (Activity, bool) {
	a, ok := t.activities[activityKey{skill, aspect, level}]
	return a, ok
}

// Prerequisites returns what a skill needs first, sorted by required skill.
// The caller must not modify the slice.
func (t *Taxonomy) Prerequisites(id ID) []Prerequisite { return t.needs[id] }

// Transfers returns the knowledge that carries over to a skill, sorted. The
// caller must not modify the slice.
func (t *Taxonomy) Transfers(to ID) []Transfer { return t.transfers[to] }

// EffortPercent scales learning time for a skill; 100 is the default.
func (t *Taxonomy) EffortPercent(id ID) int {
	if p, ok := t.effort[id]; ok {
		return p
	}
	return 100
}

func pxID(n int) ID { return ID("px:" + strconv.Itoa(n)) }

func (t *Taxonomy) add(s Skill) error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("skill %s: empty name", s.ID)
	}
	if _, ok := t.byID[s.ID]; ok {
		return fmt.Errorf("duplicate skill id %s", s.ID)
	}
	key := strings.ToLower(s.Name)
	if _, ok := t.byName[key]; ok {
		return fmt.Errorf("duplicate skill name %q", s.Name)
	}
	t.byID[s.ID] = s
	t.byName[key] = s.ID
	return nil
}

// ErrCycle is returned when prerequisites depend on each other in a loop.
var ErrCycle = errors.New("prerequisite cycle")

func (t *Taxonomy) checkPrerequisites(list []Prerequisite) error {
	needs := map[ID][]ID{}
	for _, p := range list {
		if _, ok := t.byID[p.Skill]; !ok {
			return fmt.Errorf("prerequisite for unknown skill %s", p.Skill)
		}
		if _, ok := t.byID[p.Requires]; !ok {
			return fmt.Errorf("skill %s requires unknown skill %s", p.Skill, p.Requires)
		}
		if p.Level < 1 || p.Level > 3 {
			return fmt.Errorf("skill %s: prerequisite level %d out of range", p.Skill, p.Level)
		}
		needs[p.Skill] = append(needs[p.Skill], p.Requires)
	}

	// Depth-first search; a node met again while still on the stack is a cycle.
	const visiting, done = 1, 2
	state := map[ID]int{}
	var visit func(ID) error
	visit = func(id ID) error {
		switch state[id] {
		case visiting:
			return fmt.Errorf("%w through %s", ErrCycle, id)
		case done:
			return nil
		}
		state[id] = visiting
		for _, next := range needs[id] {
			if err := visit(next); err != nil {
				return err
			}
		}
		state[id] = done
		return nil
	}
	for id := range needs {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

// Skills returns every skill sorted by name. The caller may modify the slice.
func (t *Taxonomy) Skills() []Skill { return slices.Clone(t.skills) }

// Lookup returns the skill with the given ID.
func (t *Taxonomy) Lookup(id ID) (Skill, bool) {
	s, ok := t.byID[id]
	return s, ok
}

// Resolve finds a skill by its name or alias, ignoring case.
func (t *Taxonomy) Resolve(name string) (Skill, bool) {
	id, ok := t.byName[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Skill{}, false
	}
	return t.byID[id], true
}

// CustomSkill builds a skill that the supplied graph does not contain.
func CustomSkill(name string) (Skill, bool) {
	var slug strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#':
			if dash && slug.Len() > 0 {
				slug.WriteByte('-')
			}
			slug.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	if slug.Len() == 0 {
		return Skill{}, false
	}
	return Skill{ID: ID("x:" + slug.String()), Name: name, Custom: true}, true
}
