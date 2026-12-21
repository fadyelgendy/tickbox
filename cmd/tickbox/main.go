package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/alert"
	"github.com/fadyelgendy/tickbox/internal/cli"
	"github.com/fadyelgendy/tickbox/internal/store"
	"github.com/fadyelgendy/tickbox/internal/termcolors"
	"github.com/fadyelgendy/tickbox/internal/ui"
	"github.com/fadyelgendy/tickbox/internal/update"
)

// version is set by release builds; "dev" builds never offer updates.
var version = "dev"

func run() error {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "mcp":
			return cli.RunMCP(os.Args[2:], version)
		case "agent-run":
			return cli.RunAgent(os.Args[2:])
		case "chat-run":
			return cli.RunChat(os.Args[2:])
		}
	}
	var (
		dbPath     string
		shouldSeed bool
		showVer    bool
		theme      string
		sound      bool
		notify     bool
	)
	defaultTheme := os.Getenv("TICKBOX_THEME")
	if defaultTheme == "" {
		defaultTheme = "terminal"
	}
	flag.StringVar(&dbPath, "db", "", "SQLite database path (default follows XDG_DATA_HOME)")
	flag.BoolVar(&shouldSeed, "seed", false, "insert sample tasks on first run")
	flag.BoolVar(&showVer, "version", false, "print version")
	flag.StringVar(&theme, "theme", defaultTheme, `colour theme: "terminal" follows the terminal's colours; "light" or "dark" use tickbox's own (env TICKBOX_THEME)`)
	flag.BoolVar(&sound, "sound", alert.Enabled(), "play a sound when a task is done or an agent finishes (env TICKBOX_SOUND=off turns it off)")
	flag.BoolVar(&notify, "notify", alert.NotifyEnabled(), "show an OS notification when a task is done or an agent finishes (env TICKBOX_NOTIFY=off turns it off)")
	flag.Parse()

	if showVer {
		fmt.Println("tickbox", version)
		return nil
	}
	ui.Version = version
	update.Cleanup()
	ui.SoundAlerts = sound
	ui.Notifications = notify
	switch theme {
	case "terminal":
		// Falls back to a built-in theme if the terminal doesn't answer.
		colors, _ := termcolors.Query(300 * time.Millisecond)
		ui.UseTerminalTheme(colors)
	case "dark", "builtin":
		ui.UseBuiltinTheme(false)
	case "light":
		ui.UseBuiltinTheme(true)
	default:
		return fmt.Errorf("unknown theme %q (use terminal, light or dark)", theme)
	}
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
	if _, err = program.Run(); err != nil {
		return err
	}
	if ui.RestartRequested {
		_ = db.Close()
		return restart()
	}
	return nil
}

func main() {
	if err := run(); err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		fmt.Fprintln(os.Stderr, "tickbox:", err)
		os.Exit(1)
	}
}
