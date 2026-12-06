// Package learning holds the domain types and rules. It does no I/O and reads
// no clock, so everything in it can be tested with plain values.
package learning

import "github.com/scoutmkd/skillcompiler/internal/taxonomy"

// Level is a proficiency level for one aspect of a skill.
type Level int

// The levels. LevelNone also means "not needed" in a requirement.
const (
	LevelNone Level = iota
	LevelAware
	LevelWorking
	LevelProficient
)

// Valid reports whether l is one of the defined levels.
func (l Level) Valid() bool { return l >= LevelNone && l <= LevelProficient }

// String returns the label shown to users.
func (l Level) String() string {
	switch l {
	case LevelNone:
		return "none"
	case LevelAware:
		return "aware"
	case LevelWorking:
		return "working"
	case LevelProficient:
		return "proficient"
	default:
		return "invalid"
	}
}

// Importance says how much a goal needs a skill.
type Importance string

// Unconfirmed means nobody has judged it yet, so it must not drive a path.
const (
	Must        Importance = "must"
	Nice        Importance = "nice"
	NotRequired Importance = "not_required"
	Unconfirmed Importance = "unconfirmed"
)

// Valid reports whether i is a defined importance.
func (i Importance) Valid() bool {
	switch i {
	case Must, Nice, NotRequired, Unconfirmed:
		return true
	default:
		return false
	}
}

// Origin says where a requirement came from.
type Origin string

// The origins shown to users.
const (
	Explicit Origin = "explicit"
	Inferred Origin = "inferred"
	Manual   Origin = "manual"
)

// MaxAltGroup is the highest alternative-group number the interface offers.
const MaxAltGroup = 9

// Requirement is one skill a goal asks for.
type Requirement struct {
	Skill      taxonomy.ID
	Name       string
	Concept    Level
	Practice   Level
	Importance Importance
	Origin     Origin
	Quote      string // text from the goal that mentions it; may be empty
	AltGroup   int    // requirements sharing a non-zero group are alternatives
}
