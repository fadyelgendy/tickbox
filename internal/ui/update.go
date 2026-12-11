package ui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/update"
)

// RestartRequested is set when the user installs an update and asks to
// restart; cmd/tickbox starts the new version once the program exits.
var RestartRequested bool

// updateOffer is a newer release and the dialog offering it.
type updateOffer struct {
	release    *update.Release
	open       bool
	installing bool
	installed  bool
	errorText  string
}

type updateFoundMsg struct{ release *update.Release }

type updateInstalledMsg struct{ err error }

// checkForUpdate asks GitHub for a newer release. Failures stay quiet: the
// check runs again next start.
func checkForUpdate() tea.Cmd {
	if update.Disabled(Version) {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		release, err := update.Check(ctx, Version)
		if err != nil || release == nil {
			return nil
		}
		return updateFoundMsg{release}
	}
}

// updateVisible reports whether the update dialog is showing: it waits
// behind anything else the user has open.
func (a App) updateVisible() bool {
	return a.upd.open && a.screen == screenNormal && a.confirmText == "" && !a.settings.open &&
		!a.agentDialog.open && !a.picker.open && !a.helpOpen && !a.report.open && !a.logView.open &&
		!a.files.open && a.projectEdit == projectEditNone && !a.filtering
}

func (a App) updateUpdateDialog(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	u := &a.upd
	if u.installing {
		return a, nil
	}
	switch msg.String() {
	case "esc", "l", "q":
		u.open = false
		if !u.installed {
			return a, a.showToast("Update later with U")
		}
		return a, a.showToast("Restart " + AppName + " to use v" + u.release.Version)
	case "s":
		if u.installed {
			return a, nil
		}
		_ = update.Skip(u.release.Version)
		a.upd = updateOffer{}
		return a, a.showToast("Skipped v" + strings.TrimPrefix(u.release.Version, "v"))
	case "r":
		if u.installed {
			RestartRequested = true
			return a, tea.Quit
		}
	case "u", "enter":
		if u.installed {
			RestartRequested = true
			return a, tea.Quit
		}
		u.installing = true
		u.errorText = ""
		release := u.release
		return a, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			return updateInstalledMsg{update.Apply(ctx, release, update.Terminal)}
		}
	}
	return a, nil
}

func (a App) updateDialogView() string {
	u := a.upd
	inner := clamp(a.width-16, 30, 60)
	heading := brightStyle.Render("Update available")
	version := AppName + " v" + u.release.Version + " is out. You have v" + strings.TrimPrefix(Version, "v") + "."
	lines := []string{heading, mutedStyle.Render(truncate(version, inner)), ""}
	switch {
	case u.installed:
		lines = append(lines,
			accentStyle.Render(truncate("✓ v"+u.release.Version+" is installed.", inner)),
			"",
			hint([2]string{"r", "restart now"}, [2]string{"esc", "later"}),
		)
	case u.installing:
		lines = append(lines, mutedStyle.Render("Downloading and installing…"))
	default:
		if notes := releaseNotes(u.release.Notes, inner, 8); notes != "" {
			lines = append(lines, notes, "")
		}
		if u.errorText != "" {
			lines = append(lines, errorStyle.Width(inner).Render(u.errorText), "")
		}
		lines = append(lines, hint([2]string{"u", "update now"}, [2]string{"s", "skip this version"}, [2]string{"esc", "later"}))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, lines...)
	modal := lipgloss.NewStyle().Padding(1, 3).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(modal), colorPalette.Surface)
}

// releaseNotes is the start of the release notes, cut to fit.
func releaseNotes(notes string, width, maxLines int) string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(notes, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(out) == maxLines {
			out = append(out, faintStyle.Render("…"))
			break
		}
		out = append(out, faintStyle.Render(truncate(line, width)))
	}
	return strings.Join(out, "\n")
}
