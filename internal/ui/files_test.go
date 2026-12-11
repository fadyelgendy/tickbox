package ui

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// pump runs cmd and feeds every message it produces back into the app.
func pump(t *testing.T, app App, cmd tea.Cmd) App {
	t.Helper()
	for i := 0; cmd != nil && i < 6; i++ {
		var next []tea.Cmd
		for _, msg := range runCommand(t, cmd) {
			if _, ok := msg.(toastExpiredMsg); ok {
				continue
			}
			var c tea.Cmd
			app, c = appUpdate(t, app, msg)
			next = append(next, c)
		}
		cmd = tea.Batch(next...)
	}
	return app
}

func TestAttachPreviewAndRemoveFiles(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "Has files", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	dir := t.TempDir()
	notes := filepath.Join(dir, "read me.txt")
	_ = os.WriteFile(notes, []byte("the spec says hello"), 0o644)
	pic := filepath.Join(dir, "dot.png")
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	f, _ := os.Create(pic)
	_ = png.Encode(f, img)
	_ = f.Close()

	// With no files yet, f opens straight into the path prompt.
	app = applyUpdate(t, app, keyPress("f", 'f'))
	if !app.files.open || !app.files.adding {
		t.Fatal("f did not open the attach prompt")
	}
	app = applyUpdate(t, app, tea.PasteMsg{Content: `'` + notes + `' ` + pic})
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	app = pump(t, app, cmd)
	if got := len(app.files.task.Attachments); got != 2 {
		t.Fatalf("attached %d files, want 2 (err %q)", got, app.errorText)
	}
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "read me.txt") || !strings.Contains(view, "the spec says hello") {
		t.Fatalf("files screen doesn't show the file and its preview:\n%s", view)
	}

	// Opening hands the file to the system.
	var opened string
	original := openFile
	openFile = func(p string) error { opened = p; return nil }
	t.Cleanup(func() { openFile = original })
	app = applyUpdate(t, app, keyPress("o", 'o'))
	if opened != app.files.task.Attachments[0].Path {
		t.Fatalf("opened %q", opened)
	}

	// The picture previews as half blocks.
	app, cmd = appUpdate(t, app, keyPress("j", 'j'))
	app = pump(t, app, cmd)
	if !strings.Contains(app.View().Content, "▀") {
		t.Fatal("image preview not drawn")
	}

	// d asks, y removes.
	app = applyUpdate(t, app, keyPress("d", 'd'))
	app, cmd = appUpdate(t, app, keyPress("y", 'y'))
	app = pump(t, app, cmd)
	if got := len(app.files.task.Attachments); got != 1 {
		t.Fatalf("after remove %d files", got)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.files.open {
		t.Fatal("esc did not close the files screen")
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "ATTACHMENTS") {
		t.Fatal("detail pane has no attachments section")
	}
}

func TestSplitPaths(t *testing.T) {
	home, _ := os.UserHomeDir()
	got := splitPaths("'/a b/c.txt' /d\\ e.png \"/f g\"\nfile:///h%20i.pdf ~/j")
	want := []string{"/a b/c.txt", "/d e.png", "/f g", "/h i.pdf", filepath.Join(home, "j")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitPaths = %q, want %q", got, want)
	}
}
