// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package setup

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// entry is one element to insert: array element or member found at path.
type entry struct {
	path []string // object keys down to an array; missing levels are created
	text string   // JSON of the element
}

// Target is one tool whose settings can be edited.
type Target struct {
	Name     string
	Title    string
	Exes     []string // evidence that it is installed
	Dirs     []string // relative to home, or absolute
	Evidence string   // "tested" only after a real session, see docs/compatibility.md
	Note     string
	file     func(home string) string
	entries  func(bin string) []entry
	base     string                  // content of a new file
	whole    func(bin string) string // for files that belong to us entirely
	only     string                  // GOOS restriction, "" = all, "!windows"
}

func js(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return strings.TrimSpace(b.String())
}

type m = map[string]any

const waitSec = 600

// shellLine builds a command line for bin. Most tools do not document which
// shell runs hooks on Windows, so the default form is one that cmd.exe and
// PowerShell both understand; "powershell" is for fields that name the shell.
func shellLine(bin, winShell string, args ...string) string {
	tail := " " + strings.Join(args, " ")
	if runtime.GOOS != "windows" || winShell == "sh" {
		return "'" + strings.ReplaceAll(bin, "'", `'\''`) + "'" + tail
	}
	if winShell == "powershell" {
		return "& '" + strings.ReplaceAll(bin, "'", "''") + "'" + tail
	}
	return `cmd /d /c "` + bin + `"` + tail
}

// group is the event -> [{matcher, hooks:[{type,command}]}] shape that several
// tools share. The handler differs per tool and is passed in.
func group(event, matcher string, handler m) entry {
	g := m{"hooks": []any{handler}}
	if matcher != "" {
		g["matcher"] = matcher
	}
	return entry{[]string{"hooks", event}, js(g)}
}

func home(rel string) func(string) string {
	return func(h string) string { return filepath.Join(h, filepath.FromSlash(rel)) }
}

func envHome(env, rel, file string) func(string) string {
	return func(h string) string {
		if d := os.Getenv(env); d != "" {
			return filepath.Join(d, file)
		}
		return filepath.Join(h, filepath.FromSlash(rel), file)
	}
}

// Targets returns every tool with a documented hook configuration.
func Targets() []Target {
	return []Target{
		{Name: "claude", Title: "Claude Code", Exes: []string{"claude"}, Dirs: []string{".claude"}, Evidence: "simulated",
			Note: "Terminal, desktop app and IDE extensions read the same user settings.",
			file: envHome("CLAUDE_CONFIG_DIR", ".claude", "settings.json"), base: "{\n}\n",
			entries: func(bin string) []entry {
				h := func(sec int) m {
					return m{"type": "command", "command": bin, "args": []string{"hook", "claude"}, "timeout": sec}
				}
				return []entry{group("PreToolUse", "Bash|PowerShell", h(waitSec)), group("PostToolUse", "Bash|PowerShell", h(15)),
					group("PostToolUseFailure", "Bash|PowerShell", h(15)), group("PermissionDenied", "Bash|PowerShell", h(15)), group("Stop", "", h(15)),
					group("StopFailure", "", h(15)), group("SubagentStop", "", h(15)), group("SessionEnd", "", h(5))}
			}},
		{Name: "codex", Title: "OpenAI Codex CLI and app", Exes: []string{"codex"}, Dirs: []string{".codex"}, Evidence: "simulated",
			Note: "Codex skips new hooks until you review them: open /hooks in the CLI or Settings > Hooks in the app.",
			file: envHome("CODEX_HOME", ".codex", "hooks.json"), base: "{\n}\n",
			entries: func(bin string) []entry {
				h := func(sec int) m {
					return m{"type": "command", "command": shellLine(bin, "", "hook", "codex"), "timeout": sec}
				}
				return []entry{group("PreToolUse", "^Bash$", h(waitSec)), group("PostToolUse", "^Bash$", h(15)), group("Stop", "", h(15)),
					group("Interrupt", "", h(3)), group("SubagentStop", "", h(15)), group("SessionEnd", "", h(3))}
			}},
		{Name: "cursor", Title: "Cursor", Exes: []string{"cursor", "cursor-agent"}, Dirs: []string{".cursor"}, Evidence: "simulated",
			file: home(".cursor/hooks.json"), base: "{\n  \"version\": 1\n}\n",
			entries: func(bin string) []entry {
				var out []entry
				for _, ev := range []string{"preToolUse", "postToolUse", "postToolUseFailure", "stop", "subagentStop", "sessionEnd"} {
					h := m{"command": shellLine(bin, "", "hook", "cursor"), "timeout": 15}
					if ev == "preToolUse" {
						h["timeout"] = waitSec
					}
					if strings.HasSuffix(ev, "ToolUse") || strings.HasSuffix(ev, "Failure") {
						h["matcher"] = "Shell"
					}
					out = append(out, entry{[]string{"hooks", ev}, js(h)})
				}
				return out
			}},
		{Name: "gemini", Title: "Gemini CLI", Exes: []string{"gemini"}, Dirs: []string{".gemini/settings.json"}, Evidence: "simulated",
			Note: "Google moved personal accounts to Antigravity CLI in June 2026; other accounts keep Gemini CLI.",
			file: home(".gemini/settings.json"), base: "{\n}\n",
			entries: func(bin string) []entry {
				h := func(sec int) m {
					return m{"type": "command", "name": "jerformance", "command": shellLine(bin, "", "hook", "gemini"), "timeout": sec * 1000}
				}
				return []entry{group("BeforeTool", "run_shell_command", h(waitSec)), group("AfterTool", "run_shell_command", h(15)),
					group("AfterAgent", "", h(15)), group("SessionEnd", "", h(5))}
			}},
		{Name: "copilot", Title: "GitHub Copilot CLI and VS Code", Exes: []string{"copilot"}, Dirs: []string{".copilot"}, Evidence: "simulated",
			Note: "VS Code reads the same user hooks (preview feature).",
			file: envHome("COPILOT_HOME", ".copilot", "hooks/jerformance.json"),
			whole: func(bin string) string {
				ev := m{}
				for _, n := range []string{"preToolUse", "postToolUse", "postToolUseFailure", "agentStop", "subagentStop", "sessionEnd"} {
					h := m{"type": "command", "timeoutSec": 15,
						"bash": shellLine(bin, "sh", "hook", "copilot", n), "powershell": shellLine(bin, "powershell", "hook", "copilot", n)}
					if n == "preToolUse" {
						h["timeoutSec"] = waitSec
					}
					ev[n] = []any{h}
				}
				return js(m{"version": 1, "hooks": ev}) + "\n"
			}},
		{Name: "antigravity", Title: "Google Antigravity (app, IDE, CLI)", Exes: []string{"agy", "antigravity"},
			Dirs: []string{".gemini/antigravity", ".gemini/antigravity-ide", ".gemini/antigravity-cli", ".antigravity"}, Evidence: "simulated",
			file: home(".gemini/config/hooks.json"), base: "{\n}\n",
			entries: func(bin string) []entry {
				h := func(ev string, sec int) m {
					return m{"type": "command", "command": shellLine(bin, "", "hook", "antigravity", ev), "timeout": sec}
				}
				g := func(ev string, sec int) []any { return []any{m{"matcher": "run_command", "hooks": []any{h(ev, sec)}}} }
				return []entry{{nil, `"jerformance": ` + js(m{"PreToolUse": g("PreToolUse", waitSec), "PostToolUse": g("PostToolUse", 15), "Stop": []any{h("Stop", 15)}})}}
			}},
		{Name: "devin", Title: "Devin Desktop and CLI (formerly Windsurf)", Exes: []string{"devin"}, Dirs: devinDirs(), Evidence: "simulated",
			file: func(h string) string {
				if runtime.GOOS == "windows" {
					return filepath.Join(roaming(h), "devin", "config.json")
				}
				return filepath.Join(h, ".config", "devin", "config.json")
			}, base: "{\n}\n",
			entries: func(bin string) []entry {
				h := func(sec int) m {
					return m{"type": "command", "command": shellLine(bin, "", "hook", "devin"), "timeout": sec}
				}
				return []entry{group("PreToolUse", "exec", h(waitSec)), group("PostToolUse", "exec", h(15)), group("Stop", "", h(15)), group("SessionEnd", "", h(5))}
			}},
		{Name: "windsurf", Title: "Windsurf Cascade (legacy)", Exes: []string{"windsurf"}, Dirs: []string{".codeium/windsurf"}, Evidence: "simulated",
			file: home(".codeium/windsurf/hooks.json"), base: "{\n}\n",
			entries: func(bin string) []entry {
				var out []entry
				for _, ev := range []string{"pre_run_command", "post_run_command", "post_cascade_response"} {
					out = append(out, entry{[]string{"hooks", ev}, js(m{"command": shellLine(bin, "", "hook", "windsurf"), "show_output": false})})
				}
				return out
			}},
		{Name: "kiro", Title: "Kiro CLI 3 and IDE", Exes: []string{"kiro", "kiro-cli"}, Dirs: []string{".kiro"}, Evidence: "simulated",
			Note: "User-level hooks are documented for the CLI only; the IDE documents workspace hooks.",
			file: home(".kiro/hooks/jerformance.json"),
			whole: func(bin string) string {
				var hs []any
				for _, ev := range []string{"PreToolUse", "PostToolUse", "Stop", "SubagentStop", "SessionEnd"} {
					h := m{"name": "jerformance-" + strings.ToLower(ev), "trigger": ev, "timeout": 15,
						"action": m{"type": "command", "command": shellLine(bin, "", "hook", "kiro")}}
					if strings.HasSuffix(ev, "ToolUse") {
						h["matcher"] = "shell"
					}
					if ev == "PreToolUse" {
						h["timeout"] = waitSec
					}
					hs = append(hs, h)
				}
				return js(m{"version": "v1", "hooks": hs}) + "\n"
			}},
		{Name: "cline", Title: "Cline CLI", Exes: []string{"cline"}, Dirs: []string{".cline"}, Evidence: "simulated", only: "!windows",
			Note: "File hooks; Cline documents no Windows support for them. On Windows use \"jerformance run\" or MCP.",
			file: home(".cline/hooks/PreToolUse.sh"),
			whole: func(bin string) string {
				return "#!/bin/sh\n# jerformance hook\nexec " + shellLine(bin, "", "hook", "cline") + "\n"
			}},
		{Name: "opencode", Title: "OpenCode", Exes: []string{"opencode"}, Dirs: []string{".config/opencode"}, Evidence: "simulated",
			file: home(".config/opencode/plugins/jerformance.js"), whole: func(bin string) string { return jsPlugin(bin, "opencode") }},
		{Name: "kilo", Title: "Kilo Code", Exes: []string{"kilo", "kilocode"}, Dirs: []string{".config/kilo"}, Evidence: "simulated",
			file: home(".config/kilo/plugins/jerformance.js"), whole: func(bin string) string { return jsPlugin(bin, "kilo") }},
	}
}

func roaming(h string) string {
	if a := os.Getenv("APPDATA"); a != "" && os.Getenv("JERFORMANCE_USER_HOME") == "" {
		return a
	}
	return filepath.Join(h, "AppData", "Roaming")
}

func devinDirs() []string {
	if runtime.GOOS == "windows" {
		return []string{"AppData/Roaming/devin"}
	}
	return []string{".config/devin"}
}

// Detected reports why the tool is believed to be installed.
func (t Target) Detected(home string) string {
	if os.Getenv("JERFORMANCE_USER_HOME") == "" {
		for _, x := range t.Exes {
			if p, err := exec.LookPath(x); err == nil {
				return p
			}
		}
	}
	for _, d := range t.Dirs {
		p := filepath.Join(home, filepath.FromSlash(d))
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// Supported is false where the tool documents no hooks for this system.
func (t Target) Supported() bool { return t.only == "" || runtime.GOOS != "windows" }

// jsPlugin is the bridge for tools whose hooks are JavaScript functions. The
// decision stays in the shared program; this file only passes events on.
func jsPlugin(bin, host string) string {
	b, _ := json.Marshal(bin)
	return `// jerformance hook bridge. Written by "jerformance install"; removed by "jerformance uninstall".
import { spawn } from "node:child_process"

const BIN = ` + string(b) + `

// Resolves to a reason when the command should not start now, else undefined.
function send(event) {
  return new Promise((resolve) => {
    let err = ""
    const p = spawn(BIN, ["hook", "` + host + `"], { stdio: ["pipe", "ignore", "pipe"], windowsHide: true })
    p.on("error", () => resolve(undefined)) // a missing program never blocks work
    p.stdin.on("error", () => {})
    p.stderr.on("data", (d) => { err += d })
    p.on("close", (code) => resolve(code === 2 ? err.trim() : undefined))
    p.stdin.end(JSON.stringify(event))
  })
}

export const Jerformance = async () => ({
  "tool.execute.before": async (input, output) => {
    if (input.tool !== "bash" && input.tool !== "shell") return
    const reason = await send({ event: "before", session: input.sessionID, call: input.callID, command: output.args?.command })
    if (reason) throw new Error(reason)
  },
  "tool.execute.after": async (input) => {
    if (input.tool !== "bash" && input.tool !== "shell") return
    await send({ event: "after", session: input.sessionID, call: input.callID })
  },
  event: async ({ event }) => {
    if (event.type === "session.idle") await send({ event: "turn_end", session: event.properties?.sessionID })
    if (event.type === "session.deleted") await send({ event: "session_end", session: event.properties?.info?.id })
  },
})
`
}
