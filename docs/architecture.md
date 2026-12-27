# Architecture

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

One program without a background service. Every hook, `run` and `status` opens the same small state file under a short file lock.

```
agent hook ──> adapter ──┐
jerformance run ─────────┼──> engine ──> ~/.jerformance/state.json
MCP client ──> mcp ──────┘       └──> sensors
```

| Package | Task |
|---|---|
| `internal/sys` | readings, process identity, file lock |
| `internal/core` | classification, levels, capacity, queue, `run` |
| `internal/adapter` | events and answers of each tool |
| `internal/setup` | edits settings files in place, keeps comments |
| `internal/mcp`, `internal/bench` | MCP server, benchmark |

## Rules

- The lock is held only to read and write the state, never while waiting.
- Readings and places change under the same lock, so two processes cannot take the last place together.
- Waiting jobs are served by age. A job that fits may pass an older one that does not fit yet, but may not take a place the older one could use.
- A job's id comes from tool, session and call, so a repeated event counts once and a repeated release does nothing.
- A process is identified by its number and start time, so a reused number is not mistaken for it.
- Dev servers and other non-heavy background work stop counting after 45 seconds. Heavy background work counts until it ends.
- An error inside Jerformance lets the command run. A sensor error is not treated as load.
- Agents started with `jerformance run` hold no place, because their own commands need it.

## Settings

`~/.jerformance/config.json`. Missing fields use defaults.

| Field | Default | Meaning |
|---|---|---|
| `profile` | `balanced` | `eco`, `balanced`, `performance` |
| `limits.heavy`, `limits.total` | by hardware | fixed limits instead |
| `thresholds` | see `internal/core/config.go` | limits for each level |
| `classify` | empty | program name to `light`, `normal` or `heavy` |
| `foreground_mode`, `foreground_apps` | off | one heavy job fewer while a chosen program is in front. Only its program name is read; it is not stored |
| `idle_boost` | off | more capacity while nobody uses the computer |
| `hook_wait_seconds` | 240 | longest wait inside a hook |

Windows thermal data comes from the ACPI thermal zone. This is not the processor core temperature.
