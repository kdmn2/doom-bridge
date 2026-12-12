package unpack

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.zip")
	fh, _ := os.Create(p)
	zw := zip.NewWriter(fh)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	fh.Close()
	return p
}

func TestWrappedPicksLargestWadAndMatchingPatch(t *testing.T) {
	z := makeZip(t, map[string]string{
		"sub/moon.wad": "MAINMAINMAIN", "moon.deh": "patch", "no-filter.wad": "x", "readme.txt": "r", "other.deh": "o",
	})
	dest := t.TempDir()
	loads, skipped, ok, err := Wrapped(z, dest)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(loads) != 2 || filepath.Base(loads[0]) != "moon.wad" || filepath.Base(loads[1]) != "moon.deh" {
		t.Fatalf("loads %v", loads)
	}
	if b, _ := os.ReadFile(loads[0]); string(b) != "MAINMAINMAIN" {
		t.Fatal("content")
	}
	if len(skipped) != 1 || skipped[0] != "no-filter.wad" {
		t.Fatalf("skipped %v", skipped)
	}
	if _, err := os.Stat(filepath.Join(dest, "no-filter.wad")); err == nil {
		t.Fatal("optional wad was extracted")
	}
	if _, _, _, err := Wrapped(z, dest); err != nil { // second run reuses
		t.Fatal(err)
	}
}

func TestResourceZipLeftAlone(t *testing.T) {
	z := makeZip(t, map[string]string{"DECORATE": "x", "sprites/a.png": "y"})
	if _, _, ok, err := Wrapped(z, t.TempDir()); ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestMemberNameCannotEscape(t *testing.T) {
	z := makeZip(t, map[string]string{"../../evil.wad": "x"})
	dest := t.TempDir()
	loads, _, _, err := Wrapped(z, dest)
	if err != nil || len(loads) != 1 || filepath.Dir(loads[0]) != dest {
		t.Fatalf("loads=%v err=%v", loads, err)
	}
}
