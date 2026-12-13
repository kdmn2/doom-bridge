package couchdoom

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const deckSettings = `; CouchDoom settings.
[favorites]
; Favorite games. One name per line.
items = 

[launcher]
; Which launcher CouchDoom is showing.
source = doomrunner
path = /home/deck/.local/share/DoomRunner/options.json

[added_launchers]
; Launchers you dropped onto the window. One source|path per line.
items =
`

func TestRewriteEmptyList(t *testing.T) {
	out := rewriteAddedLaunchers(deckSettings, "/lib/launchers", []string{"/lib/launchers/uzdoom/options.json", "/lib/launchers/woof/options.json"})
	want := "[added_launchers]\n; Launchers you dropped onto the window. One source|path per line.\nitems =\n    doomrunner|/lib/launchers/uzdoom/options.json\n    doomrunner|/lib/launchers/woof/options.json\n"
	if !strings.HasSuffix(out, want) {
		t.Fatalf("got:\n%s", out)
	}
	if !strings.HasPrefix(out, deckSettings[:strings.Index(deckSettings, "[added_launchers]")]) {
		t.Fatal("earlier content changed")
	}
	if again := rewriteAddedLaunchers(out, "/lib/launchers", []string{"/lib/launchers/uzdoom/options.json", "/lib/launchers/woof/options.json"}); again != out {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

func TestRewriteKeepsOthersAndDropsStaleOwned(t *testing.T) {
	in := "[launcher]\nsource = x\n\n[added_launchers]\n; note\nitems =\n    doomrunner|/home/me/mine/options.json\n    doomrunner|/lib/launchers/old/options.json\n\n[history]\nitems =\n    A\n"
	out := rewriteAddedLaunchers(in, "/lib/launchers", []string{"/lib/launchers/new/options.json"})
	for _, s := range []string{"doomrunner|/home/me/mine/options.json", "doomrunner|/lib/launchers/new/options.json", "[history]\nitems =\n    A"} {
		if !strings.Contains(out, s) {
			t.Fatalf("missing %q in:\n%s", s, out)
		}
	}
	if strings.Contains(out, "old/options.json") {
		t.Fatalf("stale entry kept:\n%s", out)
	}
	// No owned launchers left: only the user's own entry stays.
	out2 := rewriteAddedLaunchers(out, "/lib/launchers", nil)
	if strings.Contains(out2, "/lib/launchers") || !strings.Contains(out2, "/home/me/mine/options.json") {
		t.Fatalf("clearing failed:\n%s", out2)
	}
}

func TestRewriteAddsMissingSection(t *testing.T) {
	out := rewriteAddedLaunchers("[general]\nmusic = true\n", "/l", []string{"/l/a/options.json"})
	if !strings.Contains(out, "[added_launchers]") || !strings.Contains(out, "    doomrunner|/l/a/options.json") || !strings.HasPrefix(out, "[general]\nmusic = true\n") {
		t.Fatalf("got:\n%s", out)
	}
}

func TestRegisterLaunchersFile(t *testing.T) {
	dir := t.TempDir()
	if err := RegisterLaunchers(dir, "/l", nil); err != ErrNoSettings {
		t.Fatalf("err = %v", err)
	}
	os.WriteFile(filepath.Join(dir, "settings.ini"), []byte(deckSettings), 0o644)
	if err := RegisterLaunchers(dir, "/l", []string{"/l/a/options.json"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.ini"))
	if !strings.Contains(string(b), "doomrunner|/l/a/options.json") {
		t.Fatalf("not written:\n%s", b)
	}
	if bak, _ := os.ReadFile(filepath.Join(dir, "settings.ini.bridge-bak")); string(bak) != deckSettings {
		t.Fatal("backup is not the original")
	}
}
