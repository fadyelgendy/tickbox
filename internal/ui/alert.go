package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/alert"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// SoundAlerts turns on the sound played when a task is done or an agent
// finishes its run. main sets it; it is off in tests.
var SoundAlerts bool

// Notifications turns on the OS notification shown when a task is done or
// an agent finishes its run. main sets it; it is off in tests.
var Notifications bool

// playSound and sendNotification are alert.Play and alert.Notify,
// replaceable in tests.
var (
	playSound        = alert.Play
	sendNotification = alert.Notify
)

// notifyFinished returns a command that shows an OS notification naming
// the n things that just finished.
func notifyFinished(n int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if currentStore == nil {
			return nil
		}
		sendNotification(alert.Message(ctx, currentStore, n))
		return nil
	}
}

// questionWatcher spots agents that start waiting for the user.
var questionWatcher = &alert.QuestionWatcher{}

// notifyQuestions returns a command that shows an OS notification about
// agents waiting for the user's answer or approval.
func notifyQuestions(list []store.QuestionAlert) tea.Cmd {
	return func() tea.Msg {
		sendNotification(alert.QuestionMessage(list))
		return nil
	}
}

// playAlert plays the system's "done" sound, or rings the terminal bell if
// there is no sound player.
func playAlert() tea.Msg {
	if playSound() {
		return nil
	}
	return tea.RawMsg{Msg: "\a"}
}
