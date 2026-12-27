// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package adapter

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"jerformance/internal/core"
)

// Anonymised sample events, shaped after each tool's documentation. %s is the command.
var samples = []struct{ host, before, after, end string }{
	{"claude", `{"session_id":"s","transcript_path":"t","hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"c1","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","transcript_path":"t","hook_event_name":"PostToolUseFailure","tool_name":"Bash","tool_use_id":"c1","tool_input":{"command":"%s"},"error":"x"}`,
		`{"session_id":"s","transcript_path":"t","hook_event_name":"Stop"}`},
	{"codex", `{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"c1","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Bash","tool_use_id":"c1","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"Interrupt"}`},
	{"cursor", `{"conversation_id":"s","hook_event_name":"preToolUse","cursor_version":"1","tool_name":"Shell","tool_use_id":"c1","tool_input":{"command":"%s"}}`,
		`{"conversation_id":"s","hook_event_name":"postToolUse","cursor_version":"1","tool_name":"Shell","tool_use_id":"c1","tool_input":{"command":"%s"}}`,
		`{"conversation_id":"s","hook_event_name":"stop","cursor_version":"1"}`},
	{"gemini", `{"session_id":"s","hook_event_name":"BeforeTool","tool_name":"run_shell_command","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"AfterTool","tool_name":"run_shell_command","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"AfterAgent"}`},
	{"copilot preToolUse", `{"sessionId":"s","toolName":"bash","toolArgs":"{\"command\":\"%s\"}"}`,
		`{"hookEventName":"postToolUse","sessionId":"s","toolName":"bash","toolArgs":"{\"command\":\"%s\"}"}`,
		`{"hookEventName":"agentStop","sessionId":"s"}`},
	{"antigravity PreToolUse", `{"conversationId":"s","toolCall":{"id":"c1","name":"run_command","args":{"CommandLine":"%s"}}}`,
		`{"hookEventName":"PostToolUse","conversationId":"s","toolCall":{"id":"c1","name":"run_command","args":{"CommandLine":"%s"}}}`,
		`{"hookEventName":"Stop","conversationId":"s"}`},
	{"devin", `{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"exec","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"exec","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"Stop"}`},
	{"windsurf", `{"trajectory_id":"s","agent_action_name":"pre_run_command","tool_info":{"command_line":"%s"}}`,
		`{"trajectory_id":"s","agent_action_name":"post_run_command","tool_info":{"command_line":"%s"}}`,
		`{"trajectory_id":"s","agent_action_name":"post_cascade_response"}`},
	{"kiro", `{"session_id":"s","hook_event_name":"PreToolUse","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"PostToolUse","tool_input":{"command":"%s"}}`,
		`{"session_id":"s","hook_event_name":"Stop"}`},
	{"cline", `{"taskId":"s","hookName":"tool_call","tool_call":{"id":"c1","name":"run_commands","input":{"command":"%s"}}}`,
		`{"taskId":"s","hookName":"tool_result","tool_result":{"id":"c1","name":"run_commands","input":{"command":"%s"}}}`, ""},
	{"opencode", `{"event":"before","session":"s","call":"c1","command":"%s"}`, `{"event":"after","session":"s","call":"c1","command":"%s"}`, `{"event":"turn_end","session":"s"}`},
	{"kilo", `{"event":"before","session":"s","call":"c1","command":"%s"}`, `{"event":"after","session":"s","call":"c1","command":"%s"}`, `{"event":"turn_end","session":"s"}`},
}

func call(host, body string) Reply {
	name, ev, _ := strings.Cut(host, " ")
	if strings.Contains(strings.ToLower(body), `"hookeventname"`) {
		ev = "" // the body says it
	}
	return Handle(name, ev, strings.NewReader(body))
}

func setup(t *testing.T) *core.Engine {
	t.Helper()
	h := t.TempDir()
	t.Setenv("JERFORMANCE_HOME", h)
	t.Setenv("JERFORMANCE_FAKE_SENSOR", "green")
	t.Setenv("JERFORMANCE_JOB", "")
	c := core.DefaultConfig()
	c.Limits, c.HookWaitSec = core.Limits{Heavy: 1, Total: 3}, 1
	if err := core.SaveConfig(h, c); err != nil {
		t.Fatal(err)
	}
	e, err := core.Open()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func running(t *testing.T, e *core.Engine) int {
	t.Helper()
	s, err := e.Status()
	if err != nil {
		t.Fatal(err)
	}
	return s.InUse.Total
}

func TestContracts(t *testing.T) {
	for _, s := range samples {
		t.Run(s.host, func(t *testing.T) {
			e := setup(t)
			neutral := func(r Reply, what string) {
				t.Helper()
				if r.Code != 0 || r.Stderr != "" || (strings.TrimSpace(r.Stdout) != "" && strings.TrimSpace(r.Stdout) != "{}") {
					t.Errorf("%s: not neutral: %+v", what, r)
				}
			}
			neutral(call(s.host, fmt.Sprintf(s.before, "git status")), "light")
			if running(t, e) != 0 {
				t.Error("a light command took a place")
			}
			heavy := fmt.Sprintf(s.before, "npm run build")
			neutral(call(s.host, heavy), "heavy")
			neutral(call(s.host, heavy), "heavy, reported twice")
			if n := running(t, e); n != 1 {
				t.Fatalf("%d places in use, want 1", n)
			}
			neutral(call(s.host, fmt.Sprintf(s.after, "npm run build")), "after")
			if running(t, e) != 0 {
				t.Error("place not returned")
			}
			if s.end != "" { // end event missing: the end of the turn cleans up
				call(s.host, heavy)
				neutral(call(s.host, s.end), "turn end")
				if running(t, e) != 0 {
					t.Error("turn end did not clean up")
				}
			}
			// someone else holds the only heavy place
			Handle("generic", "", strings.NewReader(`{"event":"before","session":"other","call":"z","command":"cargo build"}`))
			r := call(s.host, heavy)
			if !strings.Contains(r.Stdout+r.Stderr, "has not started this command") {
				t.Fatalf("not declined: %+v", r)
			}
			if r.Code == 0 {
				var v map[string]any
				if err := json.Unmarshal([]byte(r.Stdout), &v); err != nil {
					t.Errorf("not JSON: %v", err)
				}
			}
			if strings.Contains(r.Stdout, `"allow"`) {
				t.Error("must never grant permission")
			}
		})
	}
}

func TestBrokenInputNeverBlocks(t *testing.T) {
	setup(t)
	for h := range Hosts {
		for _, in := range []string{"", "{", "null", "[]", `{"tool_input":5}`, `{"hook_event_name":"PreToolUse"}`} {
			if r := Handle(h, "", strings.NewReader(in)); r.Code != 0 || strings.Contains(r.Stdout, "deny") {
				t.Errorf("%s %q: %+v", h, in, r)
			}
		}
	}
}

func TestSameCallThroughTwoHookFilesCountsOnce(t *testing.T) {
	e := setup(t)
	body := fmt.Sprintf(samples[2].before, "npm run build") // Cursor also loads Claude Code's hooks
	call("cursor", body)
	call("claude", body)
	if n := running(t, e); n != 1 {
		t.Fatalf("counted %d times", n)
	}
}

func TestClaudeBackgroundAndSubagent(t *testing.T) {
	e := setup(t)
	call("claude", `{"session_id":"s","transcript_path":"t","agent_id":"a","hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"b1","tool_input":{"command":"npm run build","run_in_background":true}}`)
	call("claude", `{"session_id":"s","transcript_path":"t","agent_id":"a","hook_event_name":"PostToolUse","tool_name":"Bash","tool_use_id":"b1","tool_input":{"command":"npm run build","run_in_background":true},"tool_response":{"backgroundTaskId":"x"}}`)
	call("claude", `{"session_id":"s","transcript_path":"t","agent_id":"a","hook_event_name":"SubagentStop"}`)
	if running(t, e) != 1 {
		t.Error("background job lost its place")
	}
	call("claude", `{"session_id":"s","transcript_path":"t","hook_event_name":"SessionEnd"}`)
	if running(t, e) != 0 {
		t.Error("session end must free it")
	}
}
