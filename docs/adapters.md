# Writing an adapter

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

If your tool can run a program before and after a command, send it the generic form on standard input. [examples/adapter](../examples/adapter) is a complete example.

```sh
echo '{"event":"before","session":"s1","call":"1","command":"npm run build"}' | jerformance hook generic
echo '{"event":"after","session":"s1","call":"1"}' | jerformance hook generic
```

- Exit code 0: start the command. Your own permission rules still apply.
- Exit code 2: do not start it now; standard error gives the reason.
- Any other result: start the command.
- Other events: `turn_end`, `session_end`. Optional fields: `agent`, `background`.
- The call may wait up to `hook_wait_seconds`; give it a longer time limit.

## Adding a tool to this repository

1. Add a function to `Hosts` in `internal/adapter/adapter.go` that maps the tool's JSON to an `Event`, and its answer to `decline`.
2. Add sample events, without personal data, to `samples` in `adapter_test.go`. The contract test then covers start, repetition, end, turn end and refusal.
3. Add an entry to `Targets` in `internal/setup/targets.go`. The setup tests then cover preview, install, reinstall and removal.
4. Link the official documentation in [compatibility.md](compatibility.md) and state honestly what you tested.
