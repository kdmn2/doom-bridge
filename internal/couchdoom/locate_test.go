package couchdoom

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocate(t *testing.T) {
	home := t.TempDir()
	if exe, st := Locate(home, nil); exe != "" || st != "" {
		t.Fatalf("empty home: %q %q", exe, st)
	}
	os.MkdirAll(filepath.Join(home, ".local/share/couch-doom/state"), 0o755)
	if exe, st := Locate(home, nil); exe != "" || st != filepath.Join(home, ".local/share/couch-doom/state") {
		t.Fatalf("user data only: %q %q", exe, st)
	}
	bin := filepath.Join(home, "Apps/CouchDoom/CouchDoom")
	os.MkdirAll(filepath.Dir(bin), 0o755)
	os.WriteFile(bin, []byte("x"), 0o755)
	os.MkdirAll(filepath.Join(home, "Apps/CouchDoom/_internal"), 0o755)
	exe, st := Locate(home, nil)
	if exe != bin || st != filepath.Join(filepath.Dir(bin), "state") {
		t.Fatalf("packaged: %q %q", exe, st)
	}
	deep := filepath.Join(home, "Documents/doom/CouchDoom/CouchDoom")
	os.MkdirAll(filepath.Dir(deep), 0o755)
	os.WriteFile(deep, []byte("x"), 0o755)
	os.RemoveAll(filepath.Join(home, "Apps"))
	if exe, st := Locate(home, nil); exe != deep || st != filepath.Join(filepath.Dir(deep), "state") {
		t.Fatalf("Documents/doom layout: %q %q", exe, st)
	}
	os.Chmod(deep, 0o644)
	if exe, _ := Locate(home, nil); exe != "" {
		t.Fatalf("non-executable accepted: %q", exe)
	}
}

func TestLocateNearFindsProgramBesideStateFolder(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	_ = os.MkdirAll(state, 0o755)
	if LocateNear(state) != "" {
		t.Fatal("found a program that is not there")
	}
	exe := filepath.Join(dir, "couch-doom.AppImage")
	_ = os.WriteFile(exe, []byte("x"), 0o755)
	if got := LocateNear(state); got != exe {
		t.Fatalf("LocateNear = %q, want %q", got, exe)
	}
}
