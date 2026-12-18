//go:build !linux

package gamepad

// Watch reads controllers on Linux only; elsewhere the keyboard and mouse remain.
func Watch(out chan<- Action) {}
