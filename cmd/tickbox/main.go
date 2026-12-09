package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/mcp"
	"github.com/fadyelgendy/tickbox/internal/store"
	"github.com/fadyelgendy/tickbox/internal/termcolors"
	"github.com/fadyelgendy/tickbox/internal/ui"
)

var version = "0.1.0"

func run() error {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "mcp":
			return runMCP(os.Args[2:])
		case "agent-run":
			return runAgent(os.Args[2:])
		}
	}
	var (
		dbPath     string
		shouldSeed bool
		showVer    bool
		theme      string
	)
	defaultTheme := os.Getenv("TICKBOX_THEME")
	if defaultTheme == "" {
		defaultTheme = "terminal"
	}
	flag.StringVar(&dbPath, "db", "", "SQLite database path (default follows XDG_DATA_HOME)")
	flag.BoolVar(&shouldSeed, "seed", false, "insert sample tasks on first run")
	flag.BoolVar(&showVer, "version", false, "print version")
	flag.StringVar(&theme, "theme", defaultTheme, `colour theme: "terminal" follows the terminal's colours; "light" or "dark" use tickbox's own (env TICKBOX_THEME)`)
	flag.Parse()

	if showVer {
		fmt.Println("tickbox", version)
		return nil
	}
	ui.Version = version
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
	_, err = program.Run()
	return err
}

// runMCP serves the task database to AI agents over MCP on stdin/stdout.
// Nothing else may write to stdout, so the terminal is never queried.
func runMCP(args []string) error {
	flags := flag.NewFlagSet("tickbox mcp", flag.ContinueOnError)
	dbPath := flags.String("db", "", "SQLite database path (default follows XDG_DATA_HOME)")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: tickbox mcp [--db path]\n\nServes tickbox tasks to AI agents (Claude Code, Codex, …) over MCP on stdin/stdout.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *dbPath == "" {
		*dbPath = store.DefaultPath()
	}
	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	// The server stops when the agent closes stdin; Ctrl+C exits at once,
	// which SQLite's WAL journal handles safely.
	return mcp.NewServer(db, version).Serve(context.Background(), os.Stdin, os.Stdout)
}

// runAgent supervises one AI agent run. tickbox starts it, detached, when
// you assign an agent to a task; it isn't meant to be run by hand.
func runAgent(args []string) error {
	flags := flag.NewFlagSet("tickbox agent-run", flag.ContinueOnError)
	dbPath := flags.String("db", "", "SQLite database path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || flags.NArg() != 1 {
		return errors.New("usage: tickbox agent-run --db path RUN_ID")
	}
	runID, err := strconv.ParseInt(flags.Arg(0), 10, 64)
	if err != nil {
		return fmt.Errorf("bad run id %q", flags.Arg(0))
	}
	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return agent.Run(context.Background(), db, *dbPath, runID)
}

func main() {
	if err := run(); err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		fmt.Fprintln(os.Stderr, "tickbox:", err)
		os.Exit(1)
	}
}
