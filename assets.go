// Package skillcompiler embeds the files that live at the repository root.
//
// The embed directive cannot reach parent directories, so the unchanged
// skills.json is embedded here and handed to the packages that need it.
package skillcompiler

import _ "embed"

// SkillsJSON is the skill graph supplied by the competition, unmodified.
//
//go:embed skills.json
var SkillsJSON []byte
