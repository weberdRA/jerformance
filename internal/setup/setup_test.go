// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(t *testing.T) (home, bin string) {
	t.Helper()
	home = filepath.Join(t.TempDir(), "Kullanıcı Çağrı")
	t.Setenv("JERFORMANCE_USER_HOME", home)
	t.Setenv("JERFORMANCE_HOME", filepath.Join(home, ".jerformance"))
	for _, k := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME"} {
		t.Setenv(k, "")
	}
	bin, err := BinPath()
	if err != nil {
		t.Fatal(err)
	}
	return home, bin
}

func put(t *testing.T, f, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(f), 0o700)
	if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(f string) string { b, _ := os.ReadFile(f); return string(b) }

func must(t *testing.T, c Change) Change {
	t.Helper()
	if c.Err != nil {
		t.Fatalf("%s: %v", c.Tool, c.Err)
	}
	return c
}

func TestCleanInstallReinstallRemove(t *testing.T) {
	home, bin := env(t)
	for _, tg := range Targets() {
		if !tg.Supported() {
			continue
		}
		f := tg.file(home)
		if must(t, Apply(tg, home, bin, true)); read(f) != "" {
			t.Fatalf("%s: preview wrote a file", tg.Name)
		}
		must(t, Apply(tg, home, bin, false))
		first := read(f)
		if s, _ := State(tg, home); s != "installed" {
			t.Errorf("%s: state %q\n%s", tg.Name, s, first)
		}
		if strings.HasSuffix(f, ".json") {
			if _, err := parse([]byte(first)); err != nil {
				t.Errorf("%s: %v", tg.Name, err)
			}
		}
		if c := must(t, Apply(tg, home, bin, false)); read(f) != first {
			t.Errorf("%s: a second install changed the file (%s)", tg.Name, c.Action)
		}
		must(t, Apply(tg, home, "", false))
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s: left behind:\n%s", tg.Name, read(f))
		}
	}
}

const theirs = `{
  // my own notes stay
  "model": "opus",
  "hooks": {
    "PreToolUse": [
      { "matcher": "Bash", "hooks": [ { "type": "command", "command": "my-linter hook" } ] } // keep
    ]
  },
  "permissions": { "allow": ["Bash(ls:*)"], },
}
`

func TestOtherSettingsSurvive(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		home, bin := env(t)
		tg := Targets()[0]
		orig := strings.ReplaceAll(theirs, "\n", nl)
		put(t, tg.file(home), orig)
		must(t, Apply(tg, home, bin, false))
		got := read(tg.file(home))
		for _, w := range []string{"// my own notes stay", "my-linter hook", "// keep", "Bash(ls:*)", "PermissionDenied"} {
			if !strings.Contains(got, w) {
				t.Errorf("lost %q", w)
			}
		}
		if nl == "\r\n" && strings.Count(got, "\n") != strings.Count(got, "\r\n") {
			t.Error("mixed line endings")
		}
		// an edit made after the install must outlive the uninstall
		put(t, tg.file(home), strings.Replace(got, `"opus"`, `"sonnet"`, 1))
		must(t, Apply(tg, home, "", false))
		if got, want := read(tg.file(home)), strings.Replace(orig, `"opus"`, `"sonnet"`, 1); got != want {
			t.Errorf("not restored\ngot  %q\nwant %q", got, want)
		}
	}
}

func TestLegacyHooksAreReplaced(t *testing.T) {
	home, bin := env(t)
	tg := Targets()[0]
	put(t, tg.file(home), `{
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash|PowerShell", "hooks": [{"type": "command", "command": "powershell -NoProfile -File \"C:/Users/x/.claude/skills/jerformance/kanca.ps1\"", "timeout": 1300}]},
      {"hooks": [{"type": "command", "command": "other"}]}
    ],
    "Stop": [{"hooks": [{"type": "command", "command": "powershell -File \"C:/Users/x/.claude/skills/jerformance/kanca.ps1\" -TurBitti"}]}]
  }
}`)
	if _, legacy := State(tg, home); !legacy {
		t.Fatal("old hooks not noticed")
	}
	c := must(t, Apply(tg, home, bin, false))
	got := read(tg.file(home))
	if strings.Contains(got, "kanca.ps1") || !strings.Contains(got, `"other"`) || !strings.Contains(c.Action, "2 hooks") {
		t.Errorf("%s\n%s", c.Action, got)
	}
	if b, _ := filepath.Glob(filepath.Join(home, ".jerformance", "backups", "*")); len(b) != 1 {
		t.Errorf("%d backups", len(b))
	}
}

func TestDamagedOrForeignFilesAreLeftAlone(t *testing.T) {
	home, bin := env(t)
	for _, tg := range Targets() {
		if !tg.Supported() {
			continue
		}
		put(t, tg.file(home), `{"hooks": [`)
		if c := Apply(tg, home, bin, false); c.Err == nil {
			t.Errorf("%s: accepted", tg.Name)
		}
		if read(tg.file(home)) != `{"hooks": [` {
			t.Errorf("%s: changed", tg.Name)
		}
	}
}

func TestSkill(t *testing.T) {
	home, _ := env(t)
	n := 0
	for _, tg := range Targets() {
		f := tg.SkillFile(home)
		if f == "" {
			continue
		}
		n++
		must(t, ApplySkill(tg, home, true, true))
		if read(f) != "" {
			t.Fatal("preview wrote")
		}
		must(t, ApplySkill(tg, home, true, false))
		if s := read(f); !strings.HasPrefix(s, "---\nname: jerformance\n") || !strings.Contains(s, "Erdem Koçak") {
			t.Errorf("%s: %q", tg.Name, s)
		}
		must(t, ApplySkill(tg, home, false, false))
		if _, err := os.Stat(filepath.Dir(f)); err == nil {
			t.Errorf("%s: directory left", tg.Name)
		}
		put(t, f, "---\nname: something-else\n---\n")
		if ApplySkill(tg, home, true, false).Err == nil {
			t.Errorf("%s: overwrote a foreign skill", tg.Name)
		}
	}
	if n != 3 {
		t.Errorf("%d tools with skills, want 3", n)
	}
}
