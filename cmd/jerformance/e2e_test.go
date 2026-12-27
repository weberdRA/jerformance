// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These tests build the real program and use it the way a user or a tool does,
// always with a temporary user directory.

type world struct {
	t    *testing.T
	exe  string
	home string
	env  []string
}

func build(t *testing.T) *world {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Çağrı Ünlü")
	os.MkdirAll(dir, 0o700)
	exe := filepath.Join(dir, "download", "jerformance")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if b, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	w := &world{t: t, exe: exe, home: dir}
	w.env = append(os.Environ(), "JERFORMANCE_USER_HOME="+dir, "JERFORMANCE_HOME="+filepath.Join(dir, ".jerformance"),
		"JERFORMANCE_FAKE_SENSOR=green", "JERFORMANCE_JOB=", "CLAUDE_CONFIG_DIR=", "CODEX_HOME=", "COPILOT_HOME=")
	os.MkdirAll(filepath.Join(dir, ".jerformance"), 0o700)
	os.WriteFile(filepath.Join(dir, ".jerformance", "config.json"), []byte(`{"limits":{"heavy":1,"total":3},"hook_wait_seconds":1}`), 0o600)
	return w
}

func (w *world) cmd(in, name string, args ...string) (string, int) {
	w.t.Helper()
	c := exec.Command(name, args...)
	c.Env, c.Stdin = w.env, strings.NewReader(in)
	b, _ := c.CombinedOutput()
	if c.ProcessState == nil {
		w.t.Fatalf("%s did not start", name)
	}
	return string(b), c.ProcessState.ExitCode()
}

func (w *world) jobs() string {
	s, _ := w.cmd("", w.exe, "queue", "--json")
	return strings.TrimSpace(s)
}

func event(name, id string) string {
	b, _ := json.Marshal(map[string]any{"session_id": "s", "transcript_path": "t", "hook_event_name": name, "tool_name": "Bash",
		"tool_use_id": id, "tool_input": map[string]any{"command": "npm run build"}})
	return string(b)
}

type hooksFile struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Command string
			Args    []string
		}
	}
}

func TestInstalledHooksWorkInTheirShells(t *testing.T) {
	w := build(t)
	for _, d := range []string{".claude", ".codex", ".gemini"} {
		os.MkdirAll(filepath.Join(w.home, d), 0o700)
	}
	os.WriteFile(filepath.Join(w.home, ".gemini", "settings.json"), []byte("{}"), 0o600)
	if out, code := w.cmd("", w.exe, "install", "--all-detected"); code != 0 {
		t.Fatal(out)
	}
	load := func(f string) (h hooksFile) {
		b, _ := os.ReadFile(filepath.Join(w.home, f))
		if err := json.Unmarshal(b, &h); err != nil {
			t.Fatal(err)
		}
		return
	}
	claude := load(".claude/settings.json").Hooks["PreToolUse"][0].Hooks[0]
	if out, code := w.cmd(event("PreToolUse", "c1"), claude.Command, claude.Args...); code != 0 || out != "" {
		t.Fatalf("claude: %d %q", code, out)
	}
	shells := [][]string{{"sh", "-c"}}
	if runtime.GOOS == "windows" {
		shells = [][]string{{"cmd"}, {"powershell", "-NoProfile", "-Command"}}
	}
	codex := load(".codex/hooks.json").Hooks["PreToolUse"][0].Hooks[0].Command
	gemini := load(".gemini/settings.json").Hooks["BeforeTool"][0].Hooks[0].Command
	gemIn := strings.NewReplacer("PreToolUse", "BeforeTool", `"Bash"`, `"run_shell_command"`).Replace(event("PreToolUse", ""))
	for _, sh := range shells {
		run := func(line, in string) string {
			c := shellCommand(sh, line)
			c.Env, c.Stdin = w.env, strings.NewReader(in)
			b, _ := c.CombinedOutput()
			return string(b)
		}
		// Claude Code holds the only heavy place, so the others are declined
		if out := run(codex, event("PreToolUse", "x1")); !strings.Contains(out, `"permissionDecision":"deny"`) {
			t.Errorf("codex in %s: %q", sh[0], out)
		}
		if out := run(gemini, gemIn); !strings.Contains(out, `"decision":"deny"`) {
			t.Errorf("gemini in %s: %q", sh[0], out)
		}
	}
	w.cmd(event("PostToolUse", "c1"), claude.Command, claude.Args...)
	if out, _ := w.cmd(event("PreToolUse", "x1"), w.exe, "hook", "codex"); out != "" {
		t.Errorf("codex still declined after the place was free: %q", out)
	}
	bin := filepath.Join(w.home, ".jerformance", "bin", filepath.Base(w.exe))
	os.WriteFile(bin, []byte("older version"), 0o700) // update over an older file
	if out, code := w.cmd("", w.exe, "install", "--all-detected"); code != 0 || !strings.Contains(out, "already up to date") {
		t.Errorf("update: %d %s", code, out)
	}
	if out, code := w.cmd("", bin, "--version"); code != 0 || !strings.Contains(out, "Erdem Koçak") {
		t.Errorf("version: %q", out)
	}
	if out, code := w.cmd("", w.exe, "uninstall", "--all", "--purge"); code != 0 {
		t.Error(out)
	}
	if b, _ := os.ReadFile(filepath.Join(w.home, ".gemini", "settings.json")); strings.Contains(string(b), "jerformance") {
		t.Errorf("left in Gemini settings: %s", b)
	}
	for _, f := range []string{".claude/settings.json", ".claude/skills/jerformance", ".codex/hooks.json", ".jerformance"} {
		if _, err := os.Stat(filepath.Join(w.home, f)); err == nil {
			t.Errorf("%s left behind", f)
		}
	}
}

func TestInterruptWhileWaitingAndRunning(t *testing.T) {
	w := build(t)
	w.cmd(event("PreToolUse", "c1"), w.exe, "hook", "claude") // take the place
	c := exec.Command(w.exe, "run", "--class", "heavy", "--", w.exe, "_noop")
	c.Env = w.env
	ownGroup(c)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	for i := 0; !strings.Contains(w.jobs(), "waiting"); i++ {
		if i > 50 {
			t.Fatal("never queued")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := interrupt(c); err != nil {
		t.Skipf("no console to send the interrupt through: %v", err)
	}
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		c.Process.Kill()
		t.Fatal("ignored the interrupt")
	}
	if code := c.ProcessState.ExitCode(); code != 130 {
		t.Errorf("exit code %d, want 130", code)
	}
	if s := w.jobs(); strings.Contains(s, "waiting") {
		t.Errorf("ticket left: %s", s)
	}
}

func TestMCP(t *testing.T) {
	w := build(t)
	out, code := w.cmd(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_status","arguments":{}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"suggest_wait","arguments":{"class":"heavy"}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"run","arguments":{}}}
broken
`, w.exe, "mcp")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 6 {
		t.Fatalf("%d\n%s", code, out)
	}
	for i, want := range []string{`"protocolVersion":"2025-06-18"`, `suggest_wait`, `GREEN`, `wait_seconds`, `unknown tool`, `parse error`} {
		if !json.Valid([]byte(lines[i])) || !strings.Contains(lines[i], want) {
			t.Errorf("line %d: %s", i, lines[i])
		}
	}
}

func TestStateHoldsNoCommandsOrPaths(t *testing.T) {
	w := build(t)
	in := strings.Replace(event("PreToolUse", "c1"), "npm run build", "API_KEY=sk-secret123 npm run build --prefix /home/customer", 1)
	w.cmd(in, w.exe, "hook", "claude")
	b, err := os.ReadFile(filepath.Join(w.home, ".jerformance", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"secret123", "customer", "npm run"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("state contains %q: %s", bad, b)
		}
	}
}

// The user removes Jerformance with the installed program itself.
func TestInstalledProgramRemovesItself(t *testing.T) {
	w := build(t)
	tmp := filepath.Join(w.home, "geçici & tmp")
	os.MkdirAll(tmp, 0o700)
	w.env = append(w.env, "TEMP="+tmp, "TMP="+tmp, "TMPDIR="+tmp)
	os.MkdirAll(filepath.Join(w.home, ".claude"), 0o700)
	if out, code := w.cmd("", w.exe, "install", "claude"); code != 0 {
		t.Fatal(out)
	}
	bin := filepath.Join(w.home, ".jerformance", "bin", filepath.Base(w.exe))
	if out, code := w.cmd("", bin, "uninstall", "--all", "--purge"); code != 0 || strings.Contains(out, "by hand") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(w.home, ".jerformance")); err == nil {
		t.Error("program directory left behind")
	}
	for i := 0; ; i++ {
		left, err := os.ReadDir(tmp)
		if err == nil && len(left) == 0 {
			break
		}
		if i > 100 {
			t.Fatalf("temporary file left behind: %v", left)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
