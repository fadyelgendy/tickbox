// The window needs a WebView. On Linux, build with -tags purego,gtk3 (no C
// compiler; loads WebKitGTK 4.1 at run time) or -tags gtk3 (cgo); see
// "make gui". Plain builds skip it so the rest of tickbox builds anywhere.

//go:build !linux || purego || gtk3

// Command tickbox-gui is tickbox in a desktop window. It uses the same
// database as the terminal program, and both show each other's changes.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/fadyelgendy/tickbox/internal/cli"
	"github.com/fadyelgendy/tickbox/internal/gui"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// version is set by release builds; "dev" builds never offer updates.
var version = "dev"

func run() error {
	// Agents are launched through the program that assigned them, so the
	// window must answer the same subcommands as the terminal program.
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
		dbPath  string
		showVer bool
	)
	flag.StringVar(&dbPath, "db", "", "SQLite database path (default follows XDG_DATA_HOME)")
	flag.BoolVar(&showVer, "version", false, "print version")
	flag.Parse()
	if showVer {
		fmt.Println("tickbox-gui", version)
		return nil
	}
	if dbPath == "" {
		dbPath = store.DefaultPath()
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return gui.Run(db, dbPath, version)
}

func main() {
	if err := run(); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "tickbox-gui:", err)
		os.Exit(1)
	}
}
