// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"jerformance"
	"jerformance/internal/core"
)

// SkillFile is where the tool looks for the user's skills, "" if it has none.
func (t Target) SkillFile(home string) string {
	switch t.Name {
	case "claude", "codex": // next to the settings file, which honours the tool's own override
		return filepath.Join(filepath.Dir(t.file(home)), "skills", "jerformance", "SKILL.md")
	case "gemini":
		return filepath.Join(home, ".gemini", "skills", "jerformance", "SKILL.md")
	}
	return ""
}

// ApplySkill writes or removes the skill.
func ApplySkill(t Target, home string, on, dry bool) Change {
	c := Change{Tool: t.Name, File: t.SkillFile(home), Action: "nothing to remove"}
	old, err := os.ReadFile(c.File)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.Err = err
		return c
	}
	if exists && !strings.Contains(string(old), "name: jerformance") {
		c.Err = errors.New("another skill uses this name; left alone")
		return c
	}
	switch {
	case on && string(old) == jerformance.Skill:
		c.Action = "skill already up to date"
		return c
	case on && exists:
		c.Action = "update skill"
	case on:
		c.Action = "add skill"
	case exists:
		c.Action = "remove skill"
	default:
		return c
	}
	if dry {
		return c
	}
	if exists {
		if c.Err = backup(t.Name, c.File, old); c.Err != nil {
			return c
		}
	}
	if on {
		c.Err = core.WriteAtomic(c.File, []byte(jerformance.Skill), 0o644)
		return c
	}
	if c.Err = os.Remove(c.File); c.Err == nil {
		os.Remove(filepath.Dir(c.File)) // only succeeds when empty
	}
	return c
}
