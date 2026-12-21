// Package cli holds the subcommands shared by the tickbox and tickbox-gui
// programs. Agents are started through whichever program assigned them, so
// both must answer "mcp", "agent-run" and "chat-run".
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/mcp"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// RunMCP serves the task database to AI agents over MCP on stdin/stdout.
// Nothing else may write to stdout, so the terminal is never queried.
func RunMCP(args []string, version string) error {
	flags := flag.NewFlagSet("tickbox mcp", flag.ContinueOnError)
	dbPath := flags.String("db", "", "SQLite database path (default follows XDG_DATA_HOME)")
	taskID := flags.Int64("task", 0, "the task an agent run works on; questions the agent asks go to it")
	runID := flags.Int64("run", 0, "the agent run this server serves")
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
	return mcp.NewServer(db, version).ForRun(*taskID, *runID).Serve(context.Background(), os.Stdin, os.Stdout)
}

// RunAgent supervises one AI agent run. tickbox starts it, detached, when
// you assign an agent to a task; it isn't meant to be run by hand.
func RunAgent(args []string) error {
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

// RunChat writes an AI agent's reply in a task's conversation. tickbox
// starts it, detached, when you send the agent a message.
func RunChat(args []string) error {
	flags := flag.NewFlagSet("tickbox chat-run", flag.ContinueOnError)
	dbPath := flags.String("db", "", "SQLite database path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" || flags.NArg() != 1 {
		return errors.New("usage: tickbox chat-run --db path MESSAGE_ID")
	}
	id, err := strconv.ParseInt(flags.Arg(0), 10, 64)
	if err != nil {
		return fmt.Errorf("bad message id %q", flags.Arg(0))
	}
	db, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return agent.RunChat(context.Background(), db, *dbPath, id)
}
