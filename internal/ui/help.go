package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

func (a App) helpScreen() string {
	width := a.contentWidth()
	version := "v" + strings.TrimPrefix(Version, "v")
	if Version == "dev" {
		version = "dev"
	}
	title := brightStyle.Render("Keyboard shortcuts")
	versionText := mutedStyle.Render(version)
	gap := max(width-lipgloss.Width(badgeStyle.Render(AppName))-2-lipgloss.Width(title)-lipgloss.Width(versionText), 1)
	title = brightStyle.Render("Keyboard shortcuts")
	header := padRight(badgeStyle.Render(AppName)+"  "+title+strings.Repeat(" ", gap)+versionText, width)
	bodyHeight := max(a.height-2-2*a.verticalMargin(), 10)
	body := a.helpContent(width, bodyHeight)
	status := a.statusView()
	return a.frame(strings.Join([]string{header, body, status}, "\n"))
}

func (a App) helpContent(width, height int) string {
	innerWidth := max(width-8, 24)
	innerHeight := max(height-4, 8)
	columnGap := 2

	navigation := []string{
		accentStyle.Render("NAVIGATION"),
		keyHelp("↑ / k", "move up"),
		keyHelp("↓ / j", "move down"),
		keyHelp("g / G", "top / bottom"),
		keyHelp("tab", "next pane"),
		keyHelp("1 – 4", "switch view tab"),
		keyHelp("click / enter", "open details"),
		"",
		accentStyle.Render("SIDEBAR (home, agents, projects & tags)"),
		keyHelp("n", "new project"),
		keyHelp("r", "rename"),
		keyHelp("e", "agent settings"),
		keyHelp("d", "delete"),
		keyHelp("T", "show / hide tags"),
		keyHelp("enter", "filter by tag"),
	}
	tasks := []string{
		accentStyle.Render("TASKS"),
		keyHelp("a", "add task"),
		keyHelp("e", "edit task"),
		keyHelp("A", "assign / stop / resume agent"),
		keyHelp("L", "agent log"),
		keyHelp("f", "attach / preview files"),
		keyHelp("x / space", "toggle done"),
		keyHelp("d", "delete (confirm)"),
		keyHelp("p", "cycle priority"),
		keyHelp("m", "move to project"),
		keyHelp("s", "start / stop timer"),
		keyHelp("t", "time report"),
		keyHelp("u", "undo last action"),
		keyHelp("[ / ]", "move Kanban card"),
	}
	filterSort := []string{
		accentStyle.Render("FILTER & SORT"),
		keyHelp("/", "fuzzy filter"),
		keyHelp("#", "filter by tag"),
		keyHelp("o", "cycle sort order"),
		keyHelp("h", "hide / show done"),
		keyHelp("esc", "clear filter"),
		"",
		accentStyle.Render("APP"),
		keyHelp("K", "Kanban board"),
		keyHelp("ctrl+g", "ask the assistant"),
		keyHelp("?", "toggle this help"),
		keyHelp("U", "install an update"),
		keyHelp("q / ctrl+c", "quit"),
	}

	column := func(lines []string, width int) string {
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = padRight(lipgloss.NewStyle().MaxWidth(width).Render(line), width)
		}
		return strings.Join(out, "\n")
	}
	divider := faintStyle.Render(strings.Repeat("╌", innerWidth))
	if innerWidth < 90 {
		twoColumnWidth := max((innerWidth-columnGap)/2, 18)
		twoColumns := lipgloss.JoinHorizontal(lipgloss.Top,
			column(navigation, twoColumnWidth), strings.Repeat(" ", columnGap),
			column(tasks, twoColumnWidth),
		)
		filterColumn := make([]string, len(filterSort))
		for i, line := range filterSort {
			if line == "" {
				filterColumn[i] = ""
				continue
			}
			filterColumn[i] = lipgloss.NewStyle().MaxWidth(innerWidth).Render(line)
		}
		filterColumn = append(filterColumn[:6], filterColumn[7:]...)
		content := lipgloss.JoinVertical(lipgloss.Left,
			twoColumns,
			divider,
			strings.Join(filterColumn, "\n"),
		)
		return renderHelpBody(content, width, height, innerWidth, innerHeight)
	}

	columnWidth := max((innerWidth-columnGap*2)/3, 18)
	top := lipgloss.JoinHorizontal(lipgloss.Top,
		column(navigation, columnWidth), strings.Repeat(" ", columnGap),
		column(tasks, columnWidth), strings.Repeat(" ", columnGap),
		column(filterSort, columnWidth),
	)
	confirmSample := confirmBox(`Delete “Reply to design feedback thread”?  y yes  n no`, innerWidth)
	toastSample := toastBox("✓ Marked done", true)
	roomy := innerHeight >= 24
	samples := []string{}
	if roomy {
		samples = append(samples, "")
	}
	samples = append(samples, divider)
	if innerHeight >= 20 {
		samples = append(samples, "")
	}
	samples = append(samples,
		accentStyle.Render("DELETE CONFIRMATION (shown as a dialog over the screen)"),
		confirmSample,
	)
	if innerHeight >= 20 {
		samples = append(samples, "")
	}
	samples = append(samples, accentStyle.Render("TOAST AFTER AN ACTION"), toastSample)
	content := lipgloss.JoinVertical(lipgloss.Left, append([]string{top}, samples...)...)
	return renderHelpBody(content, width, height, innerWidth, innerHeight)
}

func renderHelpBody(content string, width, height, innerWidth, innerHeight int) string {
	lines := strings.Split(content, "\n")
	if len(lines) > innerHeight {
		lines = lines[:innerHeight]
	}
	for len(lines) < innerHeight {
		lines = append(lines, "")
	}
	for i, line := range lines {
		lines[i] = padRight(lipgloss.NewStyle().MaxWidth(innerWidth).Render(line), innerWidth)
	}
	return helpOverlayStyle.Width(width).Height(height).Render(strings.Join(lines, "\n"))
}

func keyHelp(key, description string) string {
	return keyStyle.Render(padRight(key, 13)) + mutedStyle.Render(description)
}

var _ = fmt.Sprintf
