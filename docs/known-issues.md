# Known issues

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

As of 0.1.0-beta.1, 27 December 2026.

## Not confirmed live

- Codex and Gemini CLI: hook commands ran in real shells with sample events, not in a session of the tool.
- Cursor, GitHub Copilot, Antigravity, Devin, Windsurf, Kiro, Cline, OpenCode, Kilo Code: sample events only. The OpenCode and Kilo Code plugin file itself was never run.
- Claude Code: confirmed in the Windows desktop app. Cancelling a command, the terminal, IDE extensions and the plugin package were not tried live.
- The MCP server: Claude Code connects to it, but its tools were not called from a real client.
- macOS and Linux run in CI only.
- The online install line was tried on Windows only, from the published 0.1.0-beta.1 release: install, status and complete removal worked. The macOS and Linux script was only checked for syntax.

## Limits

- Queued CPU-bound jobs take longer in total, about twice as long in our benchmark.
- Gemini CLI, GitHub Copilot, Devin and Windsurf report no call id that we know of. Two identical commands at the same moment in one session count as one there.
- The end of a Claude Code background command is found through a field its documentation does not mention. If that field changes, the place is kept for two minutes only.
- Antigravity does not report the end of background commands.
- Cline gets only a start hook, so a place is held for a bounded time after the command ended.
- An unknown program counts as normal, not heavy, until you set it under `classify`.
- WSL, containers and the Windows host have separate queues.
- Windows heat readings come from the ACPI zone, not the processor cores.

## Missing

- The programs are not code-signed; Windows may warn.
- No automatic connection for Aider, Continue and JetBrains Junie.
- Not measured: Jerformance's own CPU use while waiting, energy, heat, and jobs that fill memory. The benchmark ran on one laptop.
- The French, Spanish and Chinese READMEs have not been reviewed by native speakers.

## Fixed before the first release

- Ordinary background work held a place for hours and slowed other sessions.
- Hook commands for Codex and Gemini CLI worked in only one of the two Windows shells.
- `uninstall --all --purge` left the program file behind on Windows.
- The README said that no paths are written to disk, although a background job's output path is kept while it runs.
