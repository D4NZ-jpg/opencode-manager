package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

func main() {
	dbPath := flag.String("db", defaultDBPath(), "path to the OpenCode SQLite database")
	checkOnly := flag.Bool("check", false, "load the database and print a summary without starting the TUI")
	noAltScreen := flag.Bool("no-alt-screen", false, "run without the alternate terminal screen")
	flag.Parse()

	if *checkOnly {
		data, err := LoadDataset(*dbPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "opencode-manager: %v\n", err)
			os.Exit(1)
		}

		cost, tokens := totals(data.Steps)
		fmt.Printf(
			"Loaded %s sessions, %s messages, %s step finishes, %s tool calls from %s (%s, %s cost, %s tokens)\n",
			formatInt(int64(len(data.Sessions))),
			formatInt(int64(len(data.Messages))),
			formatInt(int64(len(data.Steps))),
			formatInt(int64(len(data.Tools))),
			data.DBPath,
			formatBytesSI(data.DBSizeBytes),
			formatMoney(cost),
			formatTokens(tokens),
		)
		return
	}

	model := newModel(*dbPath)
	model.altScreen = !*noAltScreen

	program := tea.NewProgram(model)
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "opencode-manager: %v\n", err)
		os.Exit(1)
	}
}
