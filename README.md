# Jerformance

**Keep your computer responsive while AI agents work.**

Created by Erdem Koçak, Weberd Agency, [weberd.net](https://weberd.net)

English · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Español](README.es.md) · [中文](README.zh.md)

You are working in Photoshop. Two coding agents start a build and a browser test at the same moment, and the computer stops responding. Jerformance puts heavy local commands from all your agents into one queue and starts them when the machine has room. Light commands such as `git status` are not queued.

## Install

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.ps1 | iex
```

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.sh | sh
```

The script downloads one program from this repository's release, compares its SHA-256 checksum, and sets up the tools it finds: Claude Code, Codex, Gemini CLI and others. Claude Code, Codex and Gemini CLI also get a `jerformance` skill, so you can ask "why is my build waiting?". No administrator rights are needed. The program is not code-signed yet, so Windows may show a warning.

Then restart open agent sessions. **Codex asks you to approve new hooks:** type `/hooks` in Codex once.

Inside Claude Code you can use the plugin instead of the settings hooks: `/plugin install jerformance --marketplace weberdRA/jerformance`. It still needs the program from the line above, and on Windows it needs Git Bash.

To see what would change first, download the archive from the release page and run `jerformance install --all-detected --dry-run`.

## Try it

This starts two heavy jobs. On a computer whose heavy limit is one, the second waits for the first.

```sh
jerformance run --class heavy -- node -e "setTimeout(()=>console.log('first done'),8000)"
jerformance run --class heavy -- node -e "console.log('second done')"
```

Run them in two terminals and look at `jerformance queue` in a third. If the command is not found, use `~/.jerformance/bin/jerformance`.

## What works where

| Connection | Tools | Evidence so far |
|---|---|---|
| Hooks, automatic | Claude Code, Codex, Gemini CLI, Cursor, GitHub Copilot CLI and VS Code, Antigravity, Devin/Windsurf, Kiro, Cline CLI (not Windows), OpenCode, Kilo Code | Sample events built from each tool's documentation. Claude Code was also confirmed in a live desktop session on Windows. **The others are not yet confirmed live.** |
| `jerformance run -- <program>` | Any local program, including Aider | Tested with real processes |
| MCP server | Any MCP client; advice only | Protocol tested; no client tested |

Details for each tool: [docs/compatibility.md](docs/compatibility.md). Everything we know to be missing or unconfirmed: [docs/known-issues.md](docs/known-issues.md).

## What it does not do

- It does not stop or slow programs that already run, and it does not touch fans, BIOS or power settings.
- It sees commands that agents start on this computer. It cannot control work in the cloud, or commands you type yourself without `jerformance run`.
- It does not approve anything. Your agent's permission questions stay as they are.
- It cannot promise that a computer never freezes. One job can be too large on its own.
- It costs time. In our CPU-bound benchmark six heavy jobs took twice as long in total, while the worst delay of a small foreground task fell from 2,067 ms to 4 ms on one laptop. See [docs/benchmarks.md](docs/benchmarks.md).

## Commands

```text
jerformance status [--json]        load, readings, capacity
jerformance queue                  what runs, what waits and why
jerformance profile eco|balanced|performance
jerformance doctor                 check the installation
jerformance integrations list
jerformance install <tool>... | --all-detected [--dry-run]
jerformance uninstall <tool>... | --all [--purge] [--dry-run]
jerformance run -- <program> <arguments>
jerformance mcp
jerformance benchmark
```

## How it decides

Available memory, CPU load, thermal data where the system offers it, battery and free disk space give one of four levels. GREEN and YELLOW allow a number of heavy jobs that depends on your hardware and profile. RED allows one job at a time. CRITICAL starts no heavy work until readings improve. A sensor that is missing counts as unknown and never holds work back.

If a hook has waited four minutes, it declines the command and tells the agent that nothing was started and that it should try again. The command keeps its place in the queue.

Settings live in `~/.jerformance/config.json`. [docs/architecture.md](docs/architecture.md) explains them.

## Uninstall

```sh
jerformance uninstall --all --purge
```

This removes only what Jerformance added. Your later changes to those settings files stay.

## Privacy

No telemetry and no network access; only the install script downloads something. Commands and code are never written to disk. The queue file holds a hashed job id, the tool's name and a general label such as "package install". While a Claude Code background job runs, it also holds the path of that job's output file, to notice its end; the entry goes away with the job. Before each change to a settings file, a copy goes to `~/.jerformance/backups`; these copies contain whatever your settings contained.

## Troubleshooting

- Run `jerformance doctor`.
- **Codex does not queue anything:** approve the hooks with `/hooks`.
- **A place stays occupied:** `jerformance queue release <id>`. This stops no process.
- **A command is judged wrongly:** `jerformance classify -- <command>` shows the result; the `classify` setting changes it per program.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). A short report that a tool works, or does not, in a live session is the most useful contribution now. [MIT License](LICENSE).
