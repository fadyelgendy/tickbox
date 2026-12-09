package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// folderBrowser picks a folder on this machine, for a project's source
// location. It lists the folders inside dir; typing filters them.
type folderBrowser struct {
	open    bool
	dir     string
	entries []folderEntry
	cursor  int
	filter  textinput.Model
	err     string
}

type folderEntry struct {
	name string
	git  bool // the folder is a git repository
}

// gitCheckLimit caps how many folders are checked for a .git folder, so
// opening a huge directory stays quick.
const gitCheckLimit = 500

// newFolderBrowser opens at start if it is a folder, else at its nearest
// existing parent, else at the home folder.
func newFolderBrowser(start string) folderBrowser {
	filter := newFormInput("type to filter")
	filter.Prompt = ""
	filter.Focus()
	b := folderBrowser{open: true, filter: filter}
	b.cd(startFolder(start))
	return b
}

func startFolder(typed string) string {
	home, _ := os.UserHomeDir()
	path := expandHome(strings.TrimSpace(typed), home)
	if path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			for dir := abs; ; dir = filepath.Dir(dir) {
				if info, err := os.Stat(dir); err == nil && info.IsDir() {
					return dir
				}
				if parent := filepath.Dir(dir); parent == dir {
					break
				}
			}
		}
	}
	if home != "" {
		return home
	}
	return string(filepath.Separator)
}

func expandHome(path, home string) string {
	if home != "" && (path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`)) {
		return filepath.Join(home, path[1:])
	}
	return path
}

// abbreviateHome shows paths inside the home folder as ~/…
func abbreviateHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return "~" + string(filepath.Separator) + rel
	}
	return path
}

// cd moves into dir and lists its folders. On error it stays put.
func (b *folderBrowser) cd(dir string) {
	items, err := os.ReadDir(dir)
	if err != nil {
		if b.dir == "" {
			b.dir = dir // nowhere else to be
		}
		b.err = "Can't open " + abbreviateHome(dir) + ": " + plainError(err)
		return
	}
	entries := make([]folderEntry, 0, len(items))
	for _, item := range items {
		isDir := item.IsDir()
		if !isDir && item.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(dir, item.Name())); err == nil && info.IsDir() {
				isDir = true
			}
		}
		if isDir {
			entries = append(entries, folderEntry{name: item.Name()})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].name) < strings.ToLower(entries[j].name)
	})
	for i := range entries {
		if i >= gitCheckLimit {
			break
		}
		if _, err := os.Stat(filepath.Join(dir, entries[i].name, ".git")); err == nil {
			entries[i].git = true
		}
	}
	b.dir, b.entries, b.cursor, b.err = dir, entries, 0, ""
	b.filter.Reset()
}

// plainError drops the path from an os error; the dialog already shows it.
func plainError(err error) string {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

// visible returns the folders matching the filter. Hidden folders only show
// when the filter starts with a dot.
func (b folderBrowser) visible() []folderEntry {
	query := strings.ToLower(b.filter.Value())
	out := make([]folderEntry, 0, len(b.entries))
	for _, e := range b.entries {
		if strings.HasPrefix(e.name, ".") && !strings.HasPrefix(query, ".") {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(e.name), query) {
			out = append(out, e)
		}
	}
	return out
}

func (b *folderBrowser) up() {
	parent := filepath.Dir(b.dir)
	if parent == b.dir {
		return
	}
	from := filepath.Base(b.dir)
	b.cd(parent)
	// Keep the cursor on the folder we came out of.
	for i, e := range b.visible() {
		if e.name == from {
			b.cursor = i
		}
	}
}

func (a App) updateFolderBrowser(msg tea.Msg) (tea.Model, tea.Cmd) {
	b := &a.settings.browser
	keyMsg, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		if paste, ok := msg.(tea.PasteMsg); ok {
			// A pasted path jumps there; anything else filters.
			path := expandHome(strings.TrimSpace(paste.Content), homeDir())
			if info, err := os.Stat(path); err == nil && info.IsDir() && filepath.IsAbs(path) {
				b.cd(path)
				return a, nil
			}
			var cmd tea.Cmd
			b.filter, cmd = b.filter.Update(msg)
			b.cursor = 0
			return a, cmd
		}
		return a, nil
	}
	matches := b.visible()
	switch keyMsg.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "esc":
		if b.filter.Value() != "" {
			b.filter.Reset()
			b.cursor = 0
			return a, nil
		}
		a.settings.browser = folderBrowser{}
		return a, nil
	case "ctrl+s":
		a.settings.source.SetValue(abbreviateHome(b.dir))
		a.settings.source.CursorEnd()
		a.settings.errorText = ""
		a.settings.browser = folderBrowser{}
		return a, nil
	case "up", "ctrl+p", "shift+tab":
		b.cursor = clamp(b.cursor-1, 0, max(len(matches)-1, 0))
		return a, nil
	case "down", "ctrl+n", "tab":
		b.cursor = clamp(b.cursor+1, 0, max(len(matches)-1, 0))
		return a, nil
	case "pgup":
		b.cursor = clamp(b.cursor-a.browserRows(), 0, max(len(matches)-1, 0))
		return a, nil
	case "pgdown":
		b.cursor = clamp(b.cursor+a.browserRows(), 0, max(len(matches)-1, 0))
		return a, nil
	case "enter", "right":
		if len(matches) > 0 {
			b.cd(filepath.Join(b.dir, matches[clamp(b.cursor, 0, len(matches)-1)].name))
		}
		return a, nil
	case "left":
		b.up()
		return a, nil
	case "backspace":
		if b.filter.Value() == "" {
			b.up()
			return a, nil
		}
	case "~":
		if b.filter.Value() == "" {
			if home := homeDir(); home != "" {
				b.cd(home)
			}
			return a, nil
		}
	}
	before := b.filter.Value()
	var cmd tea.Cmd
	b.filter, cmd = b.filter.Update(msg)
	if b.filter.Value() != before {
		b.cursor = 0
	}
	return a, cmd
}

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

func (a App) browserWidth() int { return clamp(min(a.width-6, 72), 40, 72) }

// browserRows is how many folders fit, leaving room for the dialog's
// header, filter and footer.
func (a App) browserRows() int {
	backdrop := a.height - 2 - 2*a.verticalMargin()
	return clamp(backdrop-14, 3, 14)
}

func (a App) folderBrowserView() string {
	b := a.settings.browser
	width := a.browserWidth()
	inner := width - 8

	heading := brightStyle.Render("Choose source folder")
	cancel := mutedStyle.Render("esc to cancel")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	location := textStyle.Render(truncateLeft(abbreviateHome(b.dir), inner))

	filter := b.filter
	filter.SetWidth(max(inner-6, 4))
	search := inputFocusedBoxStyle.Width(inner).Render(accentStyle.Render("/ ") + filter.View())

	matches := b.visible()
	rows := a.browserRows()
	cursor := clamp(b.cursor, 0, max(len(matches)-1, 0))
	offset := clamp(cursor-rows+1, 0, max(len(matches)-rows, 0))
	list := make([]string, 0, rows)
	for i := offset; i < min(offset+rows, len(matches)); i++ {
		entry := matches[i]
		selected := i == cursor
		prefix, nameStyle := "  ", textStyle
		if selected {
			prefix, nameStyle = cursorStyle.Render("› "), brightStyle
		}
		meta := ""
		if entry.git {
			meta = mutedStyle.Render("git")
		}
		row := prefix + nameStyle.Render(truncate(entry.name+"/", inner-8))
		row = padRight(row, inner-lipgloss.Width(meta)-1) + meta + " "
		if selected {
			row = paint(row, colorPalette.Selected)
		}
		list = append(list, row)
	}
	switch {
	case b.err != "":
		list = append(list, errorStyle.Render(truncate("  "+b.err, inner)))
	case len(matches) == 0 && b.filter.Value() != "":
		list = append(list, mutedStyle.Render("  No matching folders"))
	case len(matches) == 0:
		list = append(list, mutedStyle.Render("  No folders here"))
	}
	for len(list) < rows {
		list = append(list, "")
	}
	position := ""
	if len(matches) > 0 {
		position = faintStyle.Render(fmt.Sprintf("%d/%d", cursor+1, len(matches)))
	}
	keys := hint([2]string{"enter", "open"}, [2]string{"←", "up"}, [2]string{"ctrl+s", "choose this folder"})
	footer := keys + strings.Repeat(" ", max(inner-lipgloss.Width(keys)-lipgloss.Width(position), 1)) + position

	body := lipgloss.JoinVertical(lipgloss.Left, header, location, "", search, "", strings.Join(list, "\n"), "", footer)
	content := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(content), colorPalette.Surface)
}

// truncateLeft keeps the end of a path, which is the part that matters.
func truncateLeft(s string, width int) string {
	r := []rune(s)
	if len(r) <= width || width < 2 {
		return s
	}
	return "…" + string(r[len(r)-width+1:])
}
