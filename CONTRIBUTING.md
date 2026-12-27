# Contributing

Jerformance, created by Erdem Koçak, Weberd Agency, weberd.net

You need Go 1.24 or later; there are no other dependencies.

```sh
gofmt -l . && go vet ./... && go test ./...
```

- Tests must use `JERFORMANCE_HOME` and `JERFORMANCE_USER_HOME` in a temporary directory, never your own settings.
- Use `JERFORMANCE_FAKE_SENSOR=green|yellow|red|critical` instead of loading the computer.
- Do not claim support that was not tested. Say in the pull request what ran live and what was simulated.
- Hooks must never grant permission, download code or write commands to disk.

New tools: [docs/adapters.md](docs/adapters.md).
