# Changelog

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

## 0.1.0-beta.1

First public version, a complete rewrite in Go of a private PowerShell script. Test results of the script do not apply to it.

- One queue for all agents of a user, with four load levels and three profiles
- Hook connections for 12 tools; Claude Code confirmed live, the others tested with sample events
- `run`, `status`, `queue`, `doctor`, `benchmark`, a read-only MCP server and a skill for Claude Code, Codex and Gemini CLI
- Installer with preview, backup and complete removal, including the running program on Windows; replaces the old PowerShell hooks
