package learning

import "time"

// Limits on profile fields, in characters (years in whole years).
const (
	MaxProfileNameRunes       = 80
	MaxProfileHeadlineRunes   = 120
	MaxProfileExperienceRunes = 2000
	MaxYears                  = 60
	MaxWeeklyMinutes          = 80 * 60
)

// Profile is a developer's own account of themselves. It holds no login and no
// contact details. What the developer knows is recorded as evidence, not here.
type Profile struct {
	ID            int64
	Name          string
	Headline      string
	Experience    string // relevant experience, free text
	Years         int
	WeeklyMinutes int // time available for learning each week
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
