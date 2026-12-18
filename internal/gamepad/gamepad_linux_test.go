//go:build linux

package gamepad

import "testing"

func TestGamepadMapping(t *testing.T) {
	if m := ignoredDevices("0x28DE/0x1205, 0x17ef/0x6182,bad"); !m["28de/1205"] || !m["17ef/6182"] || len(m) != 2 {
		t.Fatalf("ignored = %v", m)
	}
	if a, ok := axisAction(7, -32767); !ok || a != Up {
		t.Fatal("D-pad up")
	}
	if _, ok := axisAction(0, 3000); ok {
		t.Fatal("dead zone")
	}
	if a, ok := buttonAction(0); !ok || a != Press {
		t.Fatal("A")
	}
}
