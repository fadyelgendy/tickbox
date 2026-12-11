package ui

import (
	"context"
	"fmt"
	"image"
	_ "image/gif" // decoders for previews
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/openfile"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// previewTextBytes is how much of a text attachment the preview reads.
const previewTextBytes = 64 * 1024

// openFile opens a file with the system's default app; replaced in tests.
var openFile = openfile.Open

// filesScreen lists a task's attachments next to a preview of the one
// under the cursor, and attaches, opens and removes files.
type filesScreen struct {
	open    bool
	task    model.Task
	cursor  int
	preview viewport.Model
	// previewKey is the attachment and width the preview was made for.
	previewKey string

	adding bool
	input  textinput.Model
	// confirmRemove is set while asking whether to remove the selected file.
	confirmRemove bool
}

type filesTaskMsg struct {
	task model.Task
	err  error
}

type filesChangedMsg struct {
	message string
	errs    []string
}

type previewMsg struct {
	key     string
	content string
}

func (a App) openFiles() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	vp := viewport.New()
	vp.SoftWrap = true
	input := newFormInput("~/Downloads/spec.pdf ~/shots/*.png (or drop files here)")
	a.files = filesScreen{open: true, task: *task, preview: vp, input: input}
	a.errorText = ""
	a.sizeFiles()
	if len(task.Attachments) == 0 {
		return a.startAttaching()
	}
	return a, a.loadPreview()
}

func (a App) startAttaching() (tea.Model, tea.Cmd) {
	a.files.adding = true
	a.files.input.SetValue("")
	a.files.input.Focus()
	return a, textinput.Blink
}

func (a *App) sizeFiles() {
	_, previewWidth, bodyHeight := a.filesGeometry()
	a.files.preview.SetWidth(max(previewWidth-4, 10))
	a.files.preview.SetHeight(max(bodyHeight-4, 3))
	a.files.input.SetWidth(max(a.contentWidth()-14, 10))
}

func (a App) filesGeometry() (listWidth, previewWidth, bodyHeight int) {
	width := a.contentWidth()
	listWidth = clamp(width/3, 24, 48)
	previewWidth = max(width-listWidth-1, 20)
	bodyHeight = max(a.height-3-2*a.verticalMargin(), 6)
	return
}

func (a App) selectedAttachment() *model.Attachment {
	atts := a.files.task.Attachments
	if a.files.cursor < 0 || a.files.cursor >= len(atts) {
		return nil
	}
	att := atts[a.files.cursor]
	return &att
}

func loadFilesTask(db *store.Store, id int64) tea.Cmd {
	return func() tea.Msg {
		task, err := db.Task(context.Background(), id)
		return filesTaskMsg{task: task, err: err}
	}
}

func (a App) updateFilesTask(msg filesTaskMsg) (tea.Model, tea.Cmd) {
	if !a.files.open {
		return a, nil
	}
	if msg.err != nil {
		// The task is gone (deleted elsewhere): close the screen.
		a.files = filesScreen{}
		return a, nil
	}
	if msg.task.ID != a.files.task.ID {
		return a, nil
	}
	a.files.task = msg.task
	a.files.cursor = clamp(a.files.cursor, 0, max(len(msg.task.Attachments)-1, 0))
	return a, a.loadPreview()
}

// loadPreview renders the selected attachment's preview in the background.
func (a *App) loadPreview() tea.Cmd {
	att := a.selectedAttachment()
	if att == nil {
		a.files.previewKey = ""
		a.files.preview.SetContent(mutedStyle.Render("No files attached yet. Press a to attach some."))
		return nil
	}
	width, height := a.files.preview.Width(), a.files.preview.Height()
	key := fmt.Sprintf("%d:%d:%d", att.ID, width, height)
	if key == a.files.previewKey {
		return nil
	}
	a.files.previewKey = key
	a.files.preview.SetContent(mutedStyle.Render("Loading…"))
	a.files.preview.GotoTop()
	at := *att
	return func() tea.Msg {
		return previewMsg{key: key, content: renderPreview(at, width, height)}
	}
}

func (a App) updatePreview(msg previewMsg) (tea.Model, tea.Cmd) {
	if a.files.open && msg.key == a.files.previewKey {
		a.files.preview.SetContent(msg.content)
		a.files.preview.GotoTop()
	}
	return a, nil
}

// renderPreview shows a text file's contents, a picture drawn with
// half-block characters, or a note on how to open anything else.
func renderPreview(att model.Attachment, width, height int) string {
	info := mutedStyle.Render(fmt.Sprintf("%s · %s", att.Mime, formatSize(att.Size)))
	switch {
	case att.IsText():
		data, err := readHead(att.Path, previewTextBytes)
		if err != nil {
			return errorStyle.Render("Couldn't read the file: " + err.Error())
		}
		text := strings.ReplaceAll(string(data), "\t", "    ")
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "�")
		}
		if att.Size > int64(len(data)) {
			text += "\n\n" + mutedStyle.Render(fmt.Sprintf("… showing the first %s; press o to open the whole file", formatSize(int64(len(data)))))
		}
		return textStyle.Render(text)
	case att.IsImage():
		if noColor() {
			return info + "\n\n" + mutedStyle.Render("Press o to open the picture.")
		}
		art, err := imageArt(att.Path, width, max(height-2, 2)*2)
		if err != nil {
			return info + "\n\n" + mutedStyle.Render("Can't preview this picture here ("+err.Error()+"). Press o to open it.")
		}
		return info + "\n\n" + art
	}
	return info + "\n\n" + mutedStyle.Render("No preview for this kind of file. Press o to open it with its app.")
}

func readHead(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}

// imageArt draws a picture in at most cols×rows pixels, two pixels per
// character cell using "▀" with a 24-bit foreground and background.
func imageArt(path string, cols, rows int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return "", fmt.Errorf("empty image")
	}
	scale := float64(cols) / float64(w)
	if sh := float64(rows) / float64(h); sh < scale {
		scale = sh
	}
	if scale > 1 {
		scale = 1
	}
	outW, outH := max(int(float64(w)*scale), 1), max(int(float64(h)*scale), 2)
	if outH%2 == 1 {
		outH++
	}
	bgR, bgG, bgB := hexRGB(colorPalette.Background)
	pixel := func(x, y int) (int, int, int) {
		sx := bounds.Min.X + min(int(float64(x)/scale), w-1)
		sy := bounds.Min.Y + min(int(float64(y)/scale), h-1)
		r, g, b, alpha := img.At(sx, sy).RGBA()
		// Blend transparent pixels onto the background. RGBA is
		// alpha-premultiplied, so only the background is scaled.
		mix := func(c uint32, base int) int {
			return min(int(c>>8)+base*int(0xffff-alpha)/0xffff, 0xff)
		}
		return mix(r, bgR), mix(g, bgG), mix(b, bgB)
	}
	var b strings.Builder
	for y := 0; y < outH; y += 2 {
		for x := 0; x < outW; x++ {
			tr, tg, tb := pixel(x, y)
			br, bgc, bb := pixel(x, y+1)
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", tr, tg, tb, br, bgc, bb)
		}
		b.WriteString("\x1b[0m")
		if y+2 < outH {
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

func formatSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// splitPaths reads one or more paths as typed, pasted or dropped into the
// terminal: separated by spaces or new lines, 'quoted', "quoted" or with
// escaped spaces, as file:// URLs, with ~ and glob patterns expanded.
func splitPaths(text string) []string {
	var fields []string
	var cur strings.Builder
	var quote rune
	escaped, have := false, false
	flush := func() {
		if have {
			fields = append(fields, cur.String())
		}
		cur.Reset()
		have = false
	}
	for _, r := range text {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped, have = false, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\\' && filepath.Separator == '/':
			escaped, have = true, true
		case r == '\'' || r == '"':
			quote, have = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		default:
			cur.WriteRune(r)
			have = true
		}
	}
	flush()
	var out []string
	for _, f := range fields {
		if strings.HasPrefix(f, "file://") {
			if u, err := url.Parse(f); err == nil {
				f = u.Path
			}
		}
		if f == "~" || strings.HasPrefix(f, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				f = filepath.Join(home, strings.TrimPrefix(f, "~"))
			}
		}
		if strings.ContainsAny(f, "*?[") {
			if matches, err := filepath.Glob(f); err == nil && len(matches) > 0 {
				out = append(out, matches...)
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

func attachFiles(db *store.Store, taskID int64, paths []string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		var names, errs []string
		for _, p := range paths {
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				errs = append(errs, filepath.Base(p)+" is a folder")
				continue
			}
			att, err := db.AddAttachment(ctx, taskID, p)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			names = append(names, att.Name)
		}
		msg := filesChangedMsg{errs: errs}
		switch len(names) {
		case 0:
		case 1:
			msg.message = "✓ Attached " + names[0]
		default:
			msg.message = fmt.Sprintf("✓ Attached %d files", len(names))
		}
		return msg
	}
}

func removeAttachment(db *store.Store, id int64) tea.Cmd {
	return func() tea.Msg {
		att, err := db.RemoveAttachment(context.Background(), id)
		if err != nil {
			return filesChangedMsg{errs: []string{err.Error()}}
		}
		return filesChangedMsg{message: "✓ Removed " + att.Name}
	}
}

func (a App) updateFilesChanged(msg filesChangedMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if msg.message != "" {
		cmds = append(cmds, a.showToast(msg.message))
	}
	if len(msg.errs) > 0 {
		a.errorAfterLoad = strings.Join(msg.errs, "; ")
	}
	cmds = append(cmds, loadSnapshot(a.currentFilter()))
	if a.files.open {
		cmds = append(cmds, loadFilesTask(a.store, a.files.task.ID))
	}
	return a, tea.Batch(cmds...)
}

func (a App) updateFiles(msg tea.Msg) (tea.Model, tea.Cmd) {
	if a.files.adding {
		if key, ok := msg.(tea.KeyPressMsg); ok {
			switch key.String() {
			case "esc":
				a.files.adding = false
				a.files.input.Blur()
				if len(a.files.task.Attachments) == 0 {
					a.files = filesScreen{}
				}
				return a, nil
			case "enter":
				paths := splitPaths(a.files.input.Value())
				if len(paths) == 0 {
					a.errorText = "Type or drop the path of a file to attach"
					return a, nil
				}
				a.files.adding = false
				a.files.input.Blur()
				a.errorText = ""
				return a, attachFiles(a.store, a.files.task.ID, paths)
			}
		}
		var cmd tea.Cmd
		a.files.input, cmd = a.files.input.Update(msg)
		return a, cmd
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return a, nil
	}
	if a.files.confirmRemove {
		a.files.confirmRemove = false
		a.confirmText = ""
		if att := a.selectedAttachment(); att != nil && (key.String() == "y" || key.String() == "Y") {
			return a, removeAttachment(a.store, att.ID)
		}
		return a, nil
	}
	switch key.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "esc", "f", "q":
		a.files = filesScreen{}
		a.errorText = ""
		return a, nil
	case "a":
		return a.startAttaching()
	case "up", "k":
		a.files.cursor = max(a.files.cursor-1, 0)
		return a, a.loadPreview()
	case "down", "j":
		a.files.cursor = min(a.files.cursor+1, max(len(a.files.task.Attachments)-1, 0))
		return a, a.loadPreview()
	case "o", "enter":
		if att := a.selectedAttachment(); att != nil {
			if err := openFile(att.Path); err != nil {
				a.errorText = "Couldn't open " + att.Name + ": " + err.Error()
				return a, nil
			}
			return a, a.showToast("↗ Opened " + att.Name)
		}
		return a, nil
	case "y":
		if att := a.selectedAttachment(); att != nil {
			return a, a.showToast("Path: " + att.Path)
		}
		return a, nil
	case "d", "x", "delete":
		if att := a.selectedAttachment(); att != nil {
			a.files.confirmRemove = true
			a.confirmText = fmt.Sprintf("Remove %q from the task?  y yes  n no", att.Name)
		}
		return a, nil
	case "g", "home":
		a.files.preview.GotoTop()
		return a, nil
	case "G", "end":
		a.files.preview.GotoBottom()
		return a, nil
	}
	var cmd tea.Cmd
	a.files.preview, cmd = a.files.preview.Update(key)
	return a, cmd
}

func (a App) filesView() string {
	width := a.contentWidth()
	listWidth, previewWidth, bodyHeight := a.filesGeometry()
	task := a.files.task
	title := truncate("“"+titleLine(task.Title, width)+"”", max(width-30, 10))
	header := padRight(badgeStyle.Render("TICKBOX")+"  "+brightStyle.Render("Attachments")+"  "+mutedStyle.Render(title), width)

	inner := max(listWidth-4, 8)
	lines := []string{sectionHeading("FILES", fmt.Sprintf("%d", len(task.Attachments)), inner)}
	if len(task.Attachments) == 0 {
		lines = append(lines, mutedStyle.Render("None yet"))
	}
	for i, att := range task.Attachments {
		icon := "▤"
		switch {
		case att.IsImage():
			icon = "▣"
		case att.IsText():
			icon = "≡"
		}
		size := formatSize(att.Size)
		name := truncate(icon+" "+att.Name, max(inner-len(size)-1, 4))
		gap := max(inner-lipgloss.Width(name)-lipgloss.Width(size), 1)
		row := textStyle.Render(name) + strings.Repeat(" ", gap) + mutedStyle.Render(size)
		if i == a.files.cursor {
			row = paint(accentStyle.Bold(true).Render(name)+strings.Repeat(" ", gap)+mutedStyle.Render(size), colorPalette.Selected)
		}
		lines = append(lines, row)
	}
	list := pane(listWidth, bodyHeight, !a.files.adding).Render(strings.Join(lines, "\n"))

	previewTitle := mutedStyle.Render("Preview")
	if att := a.selectedAttachment(); att != nil {
		previewTitle = brightStyle.Render(truncate(att.Name, max(previewWidth-6, 8)))
	}
	preview := pane(previewWidth, bodyHeight, false).Render(previewTitle + "\n\n" + a.files.preview.View())
	body := lipgloss.JoinHorizontal(lipgloss.Top, list, " ", preview)

	var bottom string
	if a.files.adding {
		bottom = keyStyle.Render("Attach: ") + a.files.input.View()
		bottom += "  " + hint([2]string{"enter", "attach"}, [2]string{"esc", "cancel"})
	} else {
		bottom = hint(
			[2]string{"a", "attach"},
			[2]string{"↑/↓", "select"},
			[2]string{"o", "open"},
			[2]string{"d", "remove"},
			[2]string{"y", "show path"},
			[2]string{"pgup/pgdn", "scroll"},
			[2]string{"esc", "close"},
		)
	}
	bottom = padRight(lipgloss.NewStyle().MaxWidth(width).Render(bottom), width)
	return a.frame(strings.Join([]string{header, body, a.statusView(), bottom}, "\n"))
}

// attachmentSection lists a task's files in the detail pane.
func attachmentSection(task model.Task, width int) string {
	lines := []string{sectionHeading("ATTACHMENTS", fmt.Sprintf("%d", len(task.Attachments)), width)}
	for _, att := range task.Attachments {
		size := formatSize(att.Size)
		name := truncate(att.Name, max(width-len(size)-1, 4))
		gap := max(width-lipgloss.Width(name)-lipgloss.Width(size), 1)
		lines = append(lines, textStyle.Render(name)+strings.Repeat(" ", gap)+mutedStyle.Render(size))
	}
	if len(task.Attachments) == 0 {
		lines = append(lines, mutedStyle.Render("Press ")+keyStyle.Render("f")+mutedStyle.Render(" to attach files"))
	} else {
		lines = append(lines, mutedStyle.Render("Press ")+keyStyle.Render("f")+mutedStyle.Render(" to preview or attach more"))
	}
	return strings.Join(lines, "\n")
}
