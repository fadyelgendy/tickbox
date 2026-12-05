package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/store"
	"github.com/fadyelgendy/tickbox/internal/ui"
)

var version = "0.1.0"

func run() error {
	var (
		dbPath     string
		shouldSeed bool
		showVer    bool
	)
	flag.StringVar(&dbPath, "db", "", "SQLite database path (default follows XDG_DATA_HOME)")
	flag.BoolVar(&shouldSeed, "seed", false, "insert sample tasks on first run")
	flag.BoolVar(&showVer, "version", false, "print version")
	flag.Parse()

	if showVer {
		fmt.Println("tickbox", version)
		return nil
	}
	ui.Version = version
	if dbPath == "" {
		dbPath = store.DefaultPath()
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if shouldSeed {
		var count int
		if err := db.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM tasks`).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if err := store.Seed(context.Background(), db); err != nil {
				return err
			}
		}
	}

	app := ui.New(db, dbPath)
	program := tea.NewProgram(app)
	_, err = program.Run()
	return err
}

func main() {
	if err := run(); err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		fmt.Fprintln(os.Stderr, "tickbox:", err)
		os.Exit(1)
	}
}
