package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/alert"
)

// SoundAlerts turns on the sound played when a task is done or an agent
// finishes its run. main sets it; it is off in tests.
var SoundAlerts bool

// playSound is alert.Play, replaceable in tests.
var playSound = alert.Play

// playAlert plays the system's "done" sound, or rings the terminal bell if
// there is no sound player.
func playAlert() tea.Msg {
	if playSound() {
		return nil
	}
	return tea.RawMsg{Msg: "\a"}
}
