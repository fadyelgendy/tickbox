package alert

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/store"
)

// NotifyEnabled reports whether OS notifications are on.
// TICKBOX_NOTIFY=off (or 0, false, no) turns them off.
func NotifyEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TICKBOX_NOTIFY"))) {
	case "off", "0", "false", "no":
		return false
	}
	return true
}

// FinishedSource lists finished work; *store.Store is one.
type FinishedSource interface {
	RecentFinished(ctx context.Context, limit int) ([]store.Finished, error)
}

// maxListed is how many finished tasks a notification names.
const maxListed = 3

// Message words a notification for the n things that just finished, naming
// them when they can be loaded.
func Message(ctx context.Context, src FinishedSource, n int) (title, body string) {
	n = max(n, 1)
	items, err := src.RecentFinished(ctx, min(n, maxListed))
	if err != nil || len(items) == 0 {
		if n == 1 {
			return "TickBox", "A task finished"
		}
		return "TickBox", fmt.Sprintf("%d tasks finished", n)
	}
	if n == 1 {
		return heading(items[0].Kind), items[0].Title
	}
	lines := make([]string, 0, len(items)+1)
	for _, item := range items {
		lines = append(lines, label(item.Kind)+": "+item.Title)
	}
	if n > len(items) {
		lines = append(lines, fmt.Sprintf("and %d more", n-len(items)))
	}
	return fmt.Sprintf("TickBox: %d tasks finished", n), strings.Join(lines, "\n")
}

func heading(kind string) string {
	switch kind {
	case "needs_review":
		return "Agent finished: ready for review"
	case "failed":
		return "Agent run failed"
	}
	return "Task done"
}

func label(kind string) string {
	switch kind {
	case "needs_review":
		return "Review"
	case "failed":
		return "Failed"
	}
	return "Done"
}

// windowsToast shows a toast through the WinRT API. The text comes in
// environment variables, so it is never parsed as PowerShell.
const windowsToast = `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
$xml = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$text = $xml.GetElementsByTagName('text')
$text.Item(0).AppendChild($xml.CreateTextNode($env:TICKBOX_NOTE_TITLE)) > $null
$text.Item(1).AppendChild($xml.CreateTextNode($env:TICKBOX_NOTE_BODY)) > $null
$app = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($app).Show([Windows.UI.Notifications.ToastNotification]::new($xml))`

// notifiers are commands that show a desktop notification, tried in order.
// Each gets the title and body as arguments or, on Windows, in env.
func notifiers(title, body string) (commands [][]string, env []string) {
	switch runtime.GOOS {
	case "darwin":
		// Passed as arguments, not spliced into the script, so quotes in a
		// task's title can't break it.
		return [][]string{{"osascript",
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			title, body}}, nil
	case "windows":
		return [][]string{{"powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", windowsToast}},
			[]string{"TICKBOX_NOTE_TITLE=" + title, "TICKBOX_NOTE_BODY=" + body}
	}
	return [][]string{{"notify-send", "--app-name=TickBox", "--icon=tickbox", "--", title, body}}, nil
}

// startNotifier is replaceable in tests.
var startNotifier = func(env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Notify shows a desktop notification without waiting for it. It reports
// false if no notifier was found.
func Notify(title, body string) bool {
	commands, env := notifiers(title, body)
	for _, command := range commands {
		if _, err := lookPath(command[0]); err != nil {
			continue
		}
		if startNotifier(env, command[0], command[1:]...) == nil {
			return true
		}
	}
	return false
}
