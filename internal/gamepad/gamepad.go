// Package gamepad reads game controllers for the window's navigation.
package gamepad

// Action is one controller command.
type Action int

const (
	Up Action = iota
	Down
	Left
	Right
	Press    // A
	Back     // B
	PrevGame // LB
	NextGame // RB
	Sync     // X
	Menu     // Start
)
