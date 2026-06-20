# OpenCode Manager

Terminal analytics and maintenance UI for the local OpenCode SQLite database.

## Run

```sh
go run .
```

By default the app reads `~/.local/share/opencode/opencode.db`. Override that with `OPENCODE_DB` or `--db`:

```sh
OPENCODE_DB=/path/to/opencode.db go run .
go run . --db /path/to/opencode.db
```

For non-interactive smoke checks, use:

```sh
go run . --check
```

## TUI Controls

- `tab` / `shift+tab`: switch screens
- `f`: cycle date filters
- `s`: cycle sort mode on table screens
- `j` / `k`: move table cursor
- `r`: reload database data
- `q`: quit

Cleanup controls require confirmation before deleting sessions. Vacuum controls use a temporary backup and restore the original database if the swap fails.

## Development

```sh
make fmt
make test
make lint
make build
go run . --check
```
