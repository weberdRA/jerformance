# Compatibility

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

Test levels:

- **Live**: a real session of the tool was delayed by the queue and finished.
- **Shell**: the installed hook command was started through real shells with sample events.
- **Sample**: sample events shaped after the documentation pass the contract tests.

Only Claude Code has reached **Live**: in the Windows desktop app a build waited for a heavy job of another program, then ran once and freed its place. A failed command, a heavy background job and a subagent also freed their places. Cancel was not tried live. "Last checked" is the date the documentation was read. Live and shell tests ran on Windows 11; macOS and Linux are covered by the CI workflow only.

| Tool | Interface | Connection | Install | Version seen | Test level | Limitation | Last checked | Source |
|---|---|---|---|---|---|---|---|---|
| Claude Code | terminal, desktop, IDE | user hooks or plugin | `install claude` | 2.1.296 | Live (desktop) | Background end detection relies on an undocumented field | 2026-12-27 | [hooks](https://code.claude.com/docs/en/hooks) |
| Codex | CLI, app | user hooks | `install codex` | 0.154.0 | Shell | User must approve hooks with `/hooks`; IDE extension unconfirmed | 2026-12-27 | [hooks](https://learn.chatgpt.com/docs/hooks) |
| Gemini CLI | terminal | user hooks | `install gemini` | not installed | Shell | No call id: two identical commands at once count as one | 2026-12-27 | [hooks](https://geminicli.com/docs/hooks/) |
| Cursor | editor, CLI | user hooks | `install cursor` | not installed | Sample | Cursor's documentation now redirects elsewhere | 2026-12-27 | [hooks](https://cursor.com/docs/agent/hooks) |
| GitHub Copilot | CLI, VS Code (preview) | user hooks | `install copilot` | not installed | Sample | No call id | 2026-12-27 | [hooks](https://docs.github.com/en/copilot/reference/hooks-reference) |
| Antigravity | app, IDE, CLI | user hooks | `install antigravity` | installed, not run | Sample | End of background commands is not reported | 2026-12-27 | [hooks](https://antigravity.google/docs/hooks) |
| Devin Desktop and CLI | app, CLI | user hooks | `install devin` | not installed | Sample | Windows shell undocumented | 2026-12-27 | [hooks](https://docs.devin.ai/desktop/cascade/hooks) |
| Windsurf Cascade (legacy) | editor | user hooks | `install windsurf` | not installed | Sample | No failure event; hook time limit undocumented | 2026-12-27 | [hooks](https://docs.windsurf.com/windsurf/cascade/hooks) |
| Kiro | CLI 3, IDE | user hooks | `install kiro` | not installed | Sample | User hooks documented for the CLI only; event format partly undocumented | 2026-12-27 | [hooks](https://kiro.dev/docs/hooks/) |
| Cline | CLI | hook file | `install cline` | not installed | Sample | Only the start hook is installed, so a place is held for a bounded time; no Windows support; VS Code extension not connected | 2026-12-27 | [repository](https://github.com/cline/cline/blob/main/sdk/examples/hooks/README.md) |
| OpenCode | terminal | plugin file | `install opencode` | not installed | Sample | The plugin file itself was not run; a second, incompatible plugin API exists | 2026-12-27 | [plugins](https://opencode.ai/docs/plugins/) |
| Kilo Code | CLI | plugin file | `install kilo` | not installed | Sample | As OpenCode | 2026-12-27 | [documentation](https://kilo.ai/docs) |

## Not integrated

| Tool | Reason | Use instead |
|---|---|---|
| Aider | no hook before commands | `jerformance run -- <test command>` as its `--test-cmd` or `--lint-cmd` |
| Continue | hooks only found in CLI source, not documented | `jerformance run`, MCP |
| JetBrains Junie | documents CLI hooks with a 10 s default limit; not implemented. No IDE hooks found | `jerformance run`, MCP |
| Roo Code | shut down in May 2026 | none |
| Cloud agents | the work runs on another computer | not possible |

## Operations

| Operation | Behaviour |
|---|---|
| Start | checked before the command; light commands pass at once |
| End, failure | frees the place; the end of a turn or session cleans up what was not reported |
| Cancel | freed at the end of the turn |
| Permission denied | freed by event in Claude Code, otherwise at the end of the turn |
| Background | keeps its place until its end is seen, at most 6 hours |
| Subagents | counted separately and freed separately where the tool reports them |
| Hook time limit | Jerformance answers before it and declines the command |

## Containers, WSL, SSH

The load is measured where the hook runs. A container, WSL and the Windows host each have their own queue and do not see each other. `jerformance status` names the environment.
