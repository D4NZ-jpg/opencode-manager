package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	dbPath := flag.String("db", defaultDBPath(), "path to the OpenCode SQLite database")
	checkOnly := flag.Bool("check", false, "load the database and print a summary without starting the TUI")
	noAltScreen := flag.Bool("no-alt-screen", false, "run without Bubble Tea's alternate screen")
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

	options := []tea.ProgramOption{}
	if !*noAltScreen {
		options = append(options, tea.WithAltScreen())
	}

	program := tea.NewProgram(newModel(*dbPath), options...)
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "opencode-manager: %v\n", err)
		os.Exit(1)
	}
}
