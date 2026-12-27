// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package adapter translates each tool's hook events into queue operations and
// each queue decision into the answer that tool documents.
//
// One rule holds for all of them: Jerformance either stays neutral, which
// leaves the tool's own permission flow as it is, or it declines to start a
// command now. It never grants permission.
package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"jerformance/internal/core"
	"jerformance/internal/sys"
)

type Kind int

const (
	Ignore Kind = iota
	Before
	After
	TurnEnd
	SubagentEnd
	SessionEnd
)

// Event is the common form of a hook call.
type Event struct {
	Host       string // the program that really called, see detectHost
	Kind       Kind
	Session    string
	Agent      string
	Call       string
	Command    string
	Background bool   // the command went on after the tool call returned
	BgFile     string // file that shows its end, where the host provides one
	borrowed   bool   // the host is running hooks written for Claude Code
}

// ID names the job. Hosts without call ids are told apart by session and
// command, so two identical commands at the same moment count as one there.
func (e Event) ID() string {
	if e.Call != "" {
		return core.JobID(e.Host, e.Session, e.Call)
	}
	return core.JobID(e.Host, e.Session, "cmd", e.Command)
}

type doc map[string]any

func (d doc) at(path ...string) any {
	var v any = map[string]any(d)
	for _, k := range path {
		if s, ok := v.(string); ok { // some hosts pass arguments as encoded JSON
			var m map[string]any
			if json.Unmarshal([]byte(s), &m) != nil {
				return nil
			}
			v = m
		}
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func (d doc) str(paths ...string) string {
	for _, p := range paths {
		if s, ok := d.at(strings.Split(p, ".")...).(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func (d doc) flag(path string) bool { b, _ := d.at(strings.Split(path, ".")...).(bool); return b }

// Hosts lists the names accepted by "jerformance hook <host>".
var Hosts = map[string]func(doc, string) Event{
	"claude": claude, "codex": codex, "cursor": cursor, "gemini": gemini, "copilot": copilot,
	"antigravity": antigravity, "devin": devin, "windsurf": windsurf, "cline": cline, "kiro": kiro,
	"opencode": opencode, "kilo": opencode, "generic": opencode,
}

// Parse turns raw hook input into an Event. event overrides the event name for
// hosts whose configuration, not their payload, says which event it is.
func Parse(host, event string, raw []byte) (Event, error) {
	f, ok := Hosts[host]
	if !ok {
		return Event{}, fmt.Errorf("unknown tool %q", host)
	}
	d := doc{}
	if err := json.Unmarshal(raw, &d); err != nil {
		return Event{}, fmt.Errorf("unreadable hook input: %w", err)
	}
	e := f(d, event)
	if e.Host == "" {
		e.Host = host
	}
	if e.Kind == Before && e.Command == "" {
		e.Kind = Ignore
	}
	return e, nil
}

func pick(name string, m map[string]Kind) Kind { return m[name] }

func claude(d doc, _ string) Event {
	// Several programs also load hooks from Claude Code's settings. Naming the
	// real caller makes their event equal to the one from their own hook file.
	if d.str("cursor_version") != "" {
		e := cursor(d, "")
		e.Host, e.borrowed = "cursor", true
		return e
	}
	name := d.str("tool_name")
	if strings.HasPrefix(name, "exec") {
		e := devin(d, "")
		e.Host, e.borrowed = "devin", true
		return e
	}
	if d.str("sessionId") != "" || (name != "" && d.str("tool_use_id") == "" && d.str("transcript_path") == "") {
		e := copilot(d, "")
		e.Host, e.borrowed = "copilot", true
		return e
	}
	e := Event{Session: d.str("session_id"), Agent: d.str("agent_id"), Call: d.str("tool_use_id"), Command: d.str("tool_input.command")}
	e.Kind = pick(d.str("hook_event_name"), map[string]Kind{"PreToolUse": Before, "PostToolUse": After, "PostToolUseFailure": After,
		"PermissionDenied": After, "Stop": TurnEnd, "StopFailure": TurnEnd, "SubagentStop": SubagentEnd, "SessionEnd": SessionEnd})
	if (e.Kind == Before || e.Kind == After) && name != "Bash" && name != "PowerShell" {
		e.Kind = Ignore
	}
	if e.Kind == After && d.str("tool_response.backgroundTaskId") != "" {
		// Not documented; observed in 2.1.296. Without the file the place is
		// only kept for a bounded time.
		e.Background, e.BgFile = true, d.str("tool_response.backgroundOutputPath")
	} else if e.Kind == After && d.flag("tool_input.run_in_background") && d.str("error") == "" {
		e.Background = true
	}
	return e
}

func codex(d doc, _ string) Event {
	e := Event{Session: d.str("session_id"), Agent: d.str("agent_id"), Call: d.str("tool_use_id"), Command: d.str("tool_input.command")}
	e.Kind = pick(d.str("hook_event_name"), map[string]Kind{"PreToolUse": Before, "PostToolUse": After, "Stop": TurnEnd,
		"Interrupt": TurnEnd, "SubagentStop": SubagentEnd, "SessionEnd": SessionEnd})
	if (e.Kind == Before || e.Kind == After) && d.str("tool_name") != "Bash" {
		e.Kind = Ignore
	}
	return e
}

func cursor(d doc, _ string) Event {
	e := Event{Session: d.str("conversation_id", "session_id"), Call: d.str("tool_use_id"), Command: d.str("tool_input.command", "command")}
	e.Kind = pick(strings.ToLower(d.str("hook_event_name")), map[string]Kind{"pretooluse": Before, "posttooluse": After, "posttoolusefailure": After,
		"stop": TurnEnd, "subagentstop": SubagentEnd, "sessionend": SessionEnd})
	if n := d.str("tool_name"); (e.Kind == Before || e.Kind == After) && n != "Shell" && n != "Bash" {
		e.Kind = Ignore
	}
	return e
}

func gemini(d doc, _ string) Event {
	e := Event{Session: d.str("session_id"), Command: d.str("tool_input.command"), Background: d.flag("tool_input.is_background")}
	e.Kind = pick(d.str("hook_event_name"), map[string]Kind{"BeforeTool": Before, "AfterTool": After, "AfterAgent": TurnEnd, "SessionEnd": SessionEnd})
	if (e.Kind == Before || e.Kind == After) && d.str("tool_name") != "run_shell_command" {
		e.Kind = Ignore
	}
	return e
}

func copilot(d doc, event string) Event {
	e := Event{Session: d.str("sessionId", "session_id"), Agent: d.str("agentId", "agent_id"),
		Command: d.str("toolArgs.command", "tool_input.command", "toolArgs.CommandLine")}
	if event == "" {
		event = d.str("hook_event_name", "hookEventName")
	}
	e.Kind = pick(strings.ToLower(event), map[string]Kind{"pretooluse": Before, "posttooluse": After, "posttoolusefailure": After,
		"agentstop": TurnEnd, "stop": TurnEnd, "subagentstop": SubagentEnd, "sessionend": SessionEnd})
	switch strings.ToLower(d.str("toolName", "tool_name")) {
	case "bash", "powershell", "run_program", "run_in_terminal":
	default:
		if e.Kind == Before || e.Kind == After {
			e.Kind = Ignore
		}
	}
	return e
}

func antigravity(d doc, event string) Event {
	e := Event{Session: d.str("conversationId"), Call: d.str("toolCall.id"), Command: d.str("toolCall.args.CommandLine")}
	if event == "" {
		event = d.str("hookEventName")
	}
	e.Kind = pick(event, map[string]Kind{"PreToolUse": Before, "PostToolUse": After, "Stop": TurnEnd})
	if n := d.str("toolCall.name"); (e.Kind == Before || e.Kind == After) && n != "run_command" {
		e.Kind = Ignore
	}
	e.Background = d.flag("toolCall.args.IsDaemon")
	return e
}

func devin(d doc, _ string) Event {
	e := Event{Session: d.str("session_id"), Call: d.str("tool_use_id"), Command: d.str("tool_input.command")}
	e.Kind = pick(d.str("hook_event_name"), map[string]Kind{"PreToolUse": Before, "PostToolUse": After, "Stop": TurnEnd, "SessionEnd": SessionEnd})
	if (e.Kind == Before || e.Kind == After) && d.str("tool_name") != "exec" {
		e.Kind = Ignore
	}
	return e
}

func windsurf(d doc, _ string) Event {
	e := Event{Session: d.str("trajectory_id"), Command: d.str("tool_info.command_line")}
	e.Kind = pick(d.str("agent_action_name"), map[string]Kind{"pre_run_command": Before, "post_run_command": After, "post_cascade_response": TurnEnd})
	return e
}

func cline(d doc, _ string) Event {
	e := Event{Session: d.str("taskId"), Call: d.str("tool_call.id", "tool_result.id"), Command: d.str("tool_call.input.command", "tool_result.input.command")}
	name := d.str("tool_call.name", "tool_result.name")
	switch d.str("hookName") {
	case "tool_call":
		e.Kind = Before
	case "tool_result":
		e.Kind = After
	}
	if e.Kind != Ignore && name != "run_commands" && name != "execute_command" {
		e.Kind = Ignore
	}
	return e
}

func kiro(d doc, _ string) Event {
	e := Event{Session: d.str("session_id"), Call: d.str("tool_use_id"), Command: d.str("tool_input.command")}
	e.Kind = pick(strings.ToLower(d.str("hook_event_name")), map[string]Kind{"pretooluse": Before, "posttooluse": After, "stop": TurnEnd,
		"subagentstop": SubagentEnd, "sessionend": SessionEnd})
	return e
}

// opencode is the documented generic form, sent by our own plugin files.
func opencode(d doc, _ string) Event {
	e := Event{Session: d.str("session"), Agent: d.str("agent"), Call: d.str("call"), Command: d.str("command")}
	e.Kind = pick(d.str("event"), map[string]Kind{"before": Before, "after": After, "turn_end": TurnEnd, "session_end": SessionEnd})
	e.Background, e.BgFile = d.flag("background"), d.str("background_file")
	return e
}

// Reply is what the hook process prints and returns.
type Reply struct {
	Stdout, Stderr string
	Code           int
}

func neutral(e Event) Reply {
	if e.borrowed {
		return Reply{}
	}
	switch e.Host {
	case "cursor", "gemini", "copilot", "antigravity", "cline":
		return Reply{Stdout: "{}\n"} // these expect JSON; an empty object carries no permission
	}
	return Reply{}
}

func decline(e Event, reason string) Reply {
	js := func(v any) Reply { b, _ := json.Marshal(v); return Reply{Stdout: string(b) + "\n"} }
	type m = map[string]any
	if e.borrowed {
		return Reply{Stderr: reason + "\n", Code: 2}
	}
	switch e.Host {
	case "claude", "codex":
		return js(m{"hookSpecificOutput": m{"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason}})
	case "cursor":
		return js(m{"permission": "deny", "user_message": reason, "agent_message": reason})
	case "gemini", "antigravity":
		return js(m{"decision": "deny", "reason": reason})
	case "devin":
		return js(m{"decision": "block", "reason": reason})
	case "copilot":
		return js(m{"permissionDecision": "deny", "permissionDecisionReason": reason})
	case "cline":
		return js(m{"cancel": true, "errorMessage": reason})
	}
	return Reply{Stderr: reason + "\n", Code: 2} // windsurf, kiro, opencode, kilo, generic
}

// maxWait keeps a hook well inside the time its host gives it.
func maxWait(host string, configured time.Duration) time.Duration {
	limit := 540 * time.Second // our entries ask for 600 s
	if host == "cline" {
		limit = 100 * time.Second // documented ceiling 120 s
	}
	return min(configured, limit)
}

// Handle processes one hook call. Any internal problem results in a neutral
// answer: a broken Jerformance must never lock anybody's terminal.
func Handle(host, event string, in io.Reader) (r Reply) {
	ev := Event{Host: host}
	defer func() {
		if p := recover(); p != nil {
			r = neutral(ev)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(in, 64<<20))
	if err != nil {
		return neutral(ev)
	}
	raw = []byte(strings.TrimPrefix(strings.TrimSpace(string(raw)), "\ufeff"))
	parsed, err := Parse(host, event, raw)
	if err != nil {
		rep := neutral(ev)
		rep.Stderr = "jerformance: " + err.Error() + "\n"
		return rep
	}
	ev = parsed
	if ev.Kind == Ignore {
		return neutral(ev)
	}
	eng, err := core.Open()
	if err != nil {
		return neutral(ev)
	}
	session, agent := core.Hash(ev.Session), core.Hash(ev.Agent)
	switch ev.Kind {
	case After:
		if ev.Background {
			eng.ToBackground(ev.ID(), ev.BgFile)
		} else {
			eng.Finish(ev.ID())
		}
	case TurnEnd:
		eng.EndScope(ev.Host, session, agent, false)
	case SubagentEnd:
		if agent != "" {
			eng.EndScope(ev.Host, session, agent, false)
		}
	case SessionEnd:
		eng.EndScope(ev.Host, session, "", true)
	case Before:
		v := core.Classify(ev.Command, eng.Config.Classify)
		if v.Class == core.Light || v.Agent || eng.Covered() {
			break
		}
		wait := maxWait(ev.Host, time.Duration(eng.Config.HookWaitSec)*time.Second)
		out, err := eng.Acquire(context.Background(), core.Request{ID: ev.ID(), Tool: ev.Host, Session: session, Agent: agent, Verdict: v,
			Owner: sys.AgentAncestor(), Lease: core.HookLease}, max(wait, time.Millisecond), nil)
		if err == nil && !out.Admitted {
			return decline(ev, fmt.Sprintf("Jerformance has not started this command, nothing was run. Reason: %s. It waited %d s and keeps its place in the queue for 10 minutes. "+
				"Continue with light work and try the same command again in about a minute. If this repeats, tell the user they can see why with \"jerformance status\".",
				out.Reason, int(out.Waited.Seconds())))
		}
	}
	return neutral(ev)
}
