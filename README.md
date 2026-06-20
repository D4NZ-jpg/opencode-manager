# OpenCode Manager

<div align="center">

![OpenCode Manager terminal dashboard demo](assets/opencode-manager.gif)

**A local terminal dashboard for understanding and maintaining your OpenCode SQLite database.**

[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![SQLite](https://img.shields.io/badge/SQLite-local-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://www.sqlite.org/)
[![Local first](https://img.shields.io/badge/data-local_first-4B5563?style=flat-square)](#privacy-and-safety)

[Features](#features) • [Getting Started](#getting-started) • [Usage](#usage) • [Screens](#screens) • [Development](#development)

</div>

OpenCode Manager reads your local OpenCode database and turns it into a fast, keyboard-driven analytics and maintenance UI. Use it to inspect sessions, spend, token usage, model mix, tool calls, storage growth, cleanup candidates, and SQLite vacuum safety without uploading your data anywhere.

> [!IMPORTANT]
> Cleanup and vacuum actions modify the selected database. The app asks for confirmation before destructive actions, but you should still keep a backup if the database is important.

## Features

- **Local analytics**: Opens `~/.local/share/opencode/opencode.db` directly and keeps all data on your machine.
- **Terminal-native visuals**: Metric cards, sparklines, gauges, block charts, scrollable panes, tables, and contextual keyboard help.
- **Cost and token insight**: Breaks down spend, input/output/reasoning tokens, cache reads/writes, providers, models, and agents.
- **Storage visibility**: Shows part data size, DB file size, SQLite page stats, reclaimable space, and storage-heavy sessions/projects.
- **Safe maintenance workflows**: Finds archived, old, large, or manually selected sessions, then confirms before deleting.
- **Vacuum planning**: Checks free space, live/dead pages, and supports direct or macOS RAM-disk vacuum flows.

## Getting Started

### Prerequisites

- Go 1.25 or newer.
- A local OpenCode SQLite database.
- A CGO-capable toolchain for `github.com/mattn/go-sqlite3`.

> [!TIP]
> If OpenCode uses the default data directory, you can usually start with `go run .` and skip all database configuration.

### Run The App

```sh
go run .
```

By default the app reads:

```text
~/.local/share/opencode/opencode.db
```

Use `OPENCODE_DB` or `--db` to point at another database:

```sh
OPENCODE_DB=/path/to/opencode.db go run .
go run . --db /path/to/opencode.db
```

### Try The Demo Data

This repo includes a small synthetic OpenCode-like database fixture for trying the UI without touching your real data:

```sh
make demo-db
go run . --db demo/opencode-demo.db
```

## Usage

### Command Line

| Command | Description |
| --- | --- |
| `go run .` | Start the interactive dashboard using the default DB path. |
| `go run . --db /path/to/opencode.db` | Start with an explicit OpenCode database. |
| `OPENCODE_DB=/path/to/opencode.db go run .` | Configure the database path through the environment. |
| `go run . --check` | Load the database and print a non-interactive summary. |
| `go run . --no-alt-screen` | Run without the alternate terminal screen. |

### Keyboard Controls

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | Move between screens. |
| `f` | Cycle date filters. |
| `s` | Cycle sort mode on table screens. |
| `j` / `k` or arrow keys | Move through tables or scroll dashboard content. |
| `pgup` / `pgdown` | Page through tables or dashboard content. |
| `?` | Toggle expanded help. |
| `r` | Reload database data. |
| `q` | Quit. |

Cleanup and vacuum screens expose additional controls in the in-app help footer.

## Screens

| Screen | What It Shows |
| --- | --- |
| Overview | Sessions, messages, cost, tokens, tool calls, storage, reclaimable space, and daily activity. |
| Sessions | Sortable session table with project, messages, cost, tokens, storage, and created date. |
| Cost | Daily spend, top expensive sessions, average step cost, and spend rollups. |
| Tokens | Input/output/reasoning/cache mix with gauges and daily token trends. |
| Models | Provider, model, and agent usage. |
| Storage | Database size, part data, dead space, and top storage-heavy sessions/projects. |
| Tools | Most-used tools and calls by day. |
| Cleanup | Archived, old, large, and manually selected deletion candidates. |
| Vacuum | SQLite page stats, reclaimable space, disk checks, and vacuum actions. |

## How It Works

OpenCode Manager is a single Go binary that queries the OpenCode SQLite schema and renders the result in a terminal UI.

| Area | Details |
| --- | --- |
| Data source | Reads `session`, `project`, `message`, and `part` tables from the OpenCode DB. |
| JSON extraction | Pulls provider/model/agent, tool names, cost, finish reason, and token fields from message and part JSON. |
| Read path | Analytics loads use a read-only SQLite connection and a bounded timeout. |
| Write path | Cleanup and vacuum actions open a write connection with foreign keys enabled. |
| UI | Built with Bubble Tea v2, Bubbles v2 components, and Lip Gloss v2 styles. |

> [!NOTE]
> Deleting a session relies on OpenCode's SQLite foreign-key cascade behavior to remove related messages and parts.

## Privacy And Safety

- No network calls are made to inspect your OpenCode data.
- The default dashboard load is read-only.
- Cleanup actions require explicit confirmation.
- Direct vacuum first writes a compacted database copy, then swaps it into place.
- RAM-disk vacuum is only implemented on macOS and also uses a compacted-copy swap flow.

## Project Layout

| Path | Purpose |
| --- | --- |
| `main.go` | CLI flags, smoke-check mode, and TUI startup. |
| `store.go` | SQLite loading, JSON extraction, date bounds, and vacuum stats. |
| `actions.go` | Session deletion and vacuum/swap workflows. |
| `ui.go` | Dashboard screens, rollups, filters, sorting, and key handling. |
| `components.go` | Bubbles components, key bindings, help, tables, and viewport setup. |
| `format.go` | Formatting helpers, bars, sparklines, and gauges. |
| `demo/opencode-demo.sql` | Synthetic demo database fixture. |
| `assets/opencode-manager.gif` | README demo image. |

## Development

```sh
make fmt
make test
make lint
make build
go run . --check
```

Useful targets:

| Target | Description |
| --- | --- |
| `make demo-db` | Rebuild the demo SQLite database and smoke-check it. |
| `make run` | Start the app with the default database path. |
| `make tidy` | Run `go mod tidy`. |
| `make readme-gif` | Regenerate the README demo asset. |

## Troubleshooting

| Problem | What To Try |
| --- | --- |
| `stat database: no such file or directory` | Run OpenCode first or pass the correct path with `--db` / `OPENCODE_DB`. |
| Build fails around SQLite or CGO | Install a C compiler/toolchain and ensure CGO is enabled. |
| Initial load feels slow | Large OpenCode databases can require time to aggregate messages, parts, tools, and storage. Use `--check` for a non-interactive smoke load. |
| Direct vacuum is refused | Free up disk space or use the RAM-disk vacuum on macOS if enough memory is available. |
| RAM-disk vacuum is unavailable | That path is macOS-only; use direct vacuum on other systems. |
