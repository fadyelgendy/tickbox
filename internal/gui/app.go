// The window needs a WebView. On Linux, build with -tags purego,gtk3 (no C
// compiler; loads WebKitGTK 4.1 at run time) or -tags gtk3 (cgo); see
// "make gui". Plain builds skip it so the rest of tickbox builds anywhere.

//go:build !linux || purego || gtk3

package gui

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fadyelgendy/tickbox/internal/alert"
	"github.com/fadyelgendy/tickbox/internal/store"
	"github.com/fadyelgendy/tickbox/internal/update"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed icon/tickbox.png
var icon []byte

// ChangedEvent tells the frontend another process (an agent, the TUI)
// changed the database, so it should reload.
const ChangedEvent = "tickbox:changed"

// DoneEvent tells the frontend a task was just marked done or an agent
// finished its run, from this window or another process, so it can play
// the alert sound.
const DoneEvent = "tickbox:done"

// refreshInterval is how often the database is checked for outside changes.
var refreshInterval = time.Second

// Run opens the tickbox window and blocks until it closes.
func Run(db *store.Store, dbPath, version string) error {
	if runtime.GOOS == "darwin" {
		// Opened from Finder, the app wouldn't find agent CLIs otherwise.
		FixPath()
	}
	dist, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return err
	}
	update.Cleanup()
	service := NewService(db, dbPath, version)
	app := application.New(application.Options{
		Name:        "TickBox",
		Description: "Tasks, projects and AI agents",
		Icon:        icon,
		Services:    []application.Service{application.NewService(service)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(dist)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux:       application.LinuxOptions{ProgramName: "tickbox"},
	})
	service.notify = func() { app.Event.Emit(ChangedEvent) }
	if alert.Enabled() {
		service.notifyDone = func() { app.Event.Emit(DoneEvent) }
	}
	service.osNotify = alert.Notify
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "TickBox",
		URL:              "/",
		Width:            1280,
		Height:           820,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: application.NewRGB(0x0B, 0x0B, 0x10),
		DevToolsEnabled:  os.Getenv("TICKBOX_DEVTOOLS") != "",
		Linux:            application.LinuxWindow{Icon: icon},
	})
	return app.Run()
}

// ServiceStartup watches the database for changes made by other processes.
// PRAGMA data_version only moves when another connection commits, so the
// window's own writes don't trigger a reload.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go s.watch(ctx)
	return nil
}

func (s *Service) watch(ctx context.Context) {
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	var last int64 = -1
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		c, cancel := context.WithTimeout(ctx, time.Second)
		version, err := s.db.DataVersion(c)
		// Completions are checked every tick, not only on outside changes,
		// so tasks done in this window ring too.
		s.checkDone(c)
		cancel()
		if err != nil {
			continue
		}
		if last >= 0 && version != last && s.notify != nil {
			s.notify()
		}
		last = version
	}
}

// ChooseFolder opens the system folder picker, starting at start (or the
// home folder). It returns "" if the user cancels.
func (s *Service) ChooseFolder(start string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", nil
	}
	dir := expandHome(strings.TrimSpace(start))
	if info, err := os.Stat(dir); dir == "" || err != nil || !info.IsDir() {
		dir, _ = os.UserHomeDir()
	}
	dialog := app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle("Choose the project's source folder").
		SetButtonText("Choose").
		SetDirectory(dir)
	if window := app.Window.Current(); window != nil {
		dialog = dialog.AttachToWindow(window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	return path, nil
}

// ChooseBinary opens the system file picker to choose an agent executable.
// It returns "" if the user cancels.
func (s *Service) ChooseBinary(start string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", nil
	}
	dir := expandHome(strings.TrimSpace(start))
	if dir != "" {
		if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			dir = filepath.Dir(dir)
		}
	}
	if info, err := os.Stat(dir); dir == "" || err != nil || !info.IsDir() {
		dir, _ = os.UserHomeDir()
	}
	dialog := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetTitle("Choose agent executable").
		SetButtonText("Choose").
		SetDirectory(dir)
	if window := app.Window.Current(); window != nil {
		dialog = dialog.AttachToWindow(window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	return path, nil
}

// ChooseFiles opens the system file picker to choose files to attach.
// It returns nothing if the user cancels.
func (s *Service) ChooseFiles() ([]string, error) {
	app := application.Get()
	if app == nil {
		return nil, nil
	}
	home, _ := os.UserHomeDir()
	dialog := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetTitle("Attach files").
		SetButtonText("Attach").
		SetDirectory(home)
	if window := app.Window.Current(); window != nil {
		dialog = dialog.AttachToWindow(window)
	}
	return dialog.PromptForMultipleSelection()
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}

// RestartApp starts the program again, which after InstallUpdate is the
// new version, and closes this window.
func (s *Service) RestartApp() error {
	exe, err := update.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	if runtime.GOOS == "darwin" {
		// Relaunch the bundle so macOS treats it as the same app.
		if bundle := strings.TrimSuffix(exe, "/Contents/MacOS/tickbox-gui"); bundle != exe {
			cmd = exec.Command("open", "-n", bundle)
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	if app := application.Get(); app != nil {
		app.Quit()
	}
	return nil
}
