// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package jerformance holds the files that are built into the program.
package jerformance

import _ "embed"

// Skill is the agent skill that "jerformance install" writes for tools that
// support skills.
//
//go:embed skills/jerformance/SKILL.md
var Skill string
