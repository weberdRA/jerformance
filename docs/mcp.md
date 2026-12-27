# MCP server

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

`jerformance mcp` offers three read-only tools: `get_status`, `get_capacity` and `suggest_wait`. It gives advice; it reserves nothing and runs nothing. Hooks do the actual queueing.

Most clients accept this form. Use the full path; on Windows write `C:\\Users\\you\\.jerformance\\bin\\jerformance.exe`.

```json
{ "mcpServers": { "jerformance": { "command": "/home/you/.jerformance/bin/jerformance", "args": ["mcp"] } } }
```

Codex, in `~/.codex/config.toml`:

```toml
[mcp_servers.jerformance]
command = "/home/you/.jerformance/bin/jerformance"
args = ["mcp"]
```

Connection test without a client:

```sh
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | jerformance mcp
```
