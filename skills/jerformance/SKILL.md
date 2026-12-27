---
name: jerformance
description: Keeps the computer responsive while AI agents work by queueing heavy local commands (builds, tests, installs, video encoding) by CPU, memory and heat. Use when the user asks about computer load, the job queue, why a command is waiting, or wants to change the Jerformance profile, check it or remove it.
---

# Jerformance

Created by Erdem Koçak, Weberd Agency, https://weberd.net

Hooks do the work automatically. This skill is only for questions and settings; the queue does not depend on it.

The program is `~/.jerformance/bin/jerformance` (`jerformance.exe` on Windows). In PowerShell call it as `& "$HOME\.jerformance\bin\jerformance.exe" status`.

| The user wants | Run |
|---|---|
| Current load and capacity | `jerformance status` |
| What is running or waiting, and why | `jerformance queue` |
| Less or more parallel work | `jerformance profile eco`, `balanced` or `performance` |
| To know whether it is set up properly | `jerformance doctor` |
| To remove it | `jerformance uninstall --all` |

## Rules

- If a command was declined with "Jerformance has not started this command", nothing was run. Do light work and try the same command again in about a minute. Do not look for a way around the queue.
- If the hooks are not active in this tool (see `jerformance integrations list`), start heavy commands as `jerformance run -- <program> <arguments>`.
- Change the profile, install or uninstall only when the user asks.
- If the program is missing, tell the user and point to the installation section of the project's README. Do not download it yourself.
- Answer in the user's language, briefly.
