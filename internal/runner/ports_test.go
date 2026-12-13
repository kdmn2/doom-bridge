package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func touchExe(t *testing.T, p string, mode os.FileMode) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("x"), mode); err != nil {
		t.Fatal(err)
	}
}

func TestScanAndAddPorts(t *testing.T) {
	home := t.TempDir()
	touchExe(t, filepath.Join(home, "Apps/gzdoom/gzdoom"), 0o755)
	touchExe(t, filepath.Join(home, "Apps/woof/Woof-14.0.AppImage"), 0o755)
	touchExe(t, filepath.Join(home, "Apps/uzdoom/uzdoom"), 0o644)           // not executable
	touchExe(t, filepath.Join(home, "Apps/dsda-doom/dsda-doom.wad"), 0o755) // wrong name
	touchExe(t, filepath.Join(home, "Apps/a/b/c/d/nugget-doom"), 0o755)     // too deep
	touchExe(t, filepath.Join(home, "Apps/Helion/Helion"), 0o755)
	touchExe(t, filepath.Join(home, "Apps/Helion/Helion.dll"), 0o755) // not the launcher
	pathDir := t.TempDir()
	touchExe(t, filepath.Join(pathDir, "dsda-doom"), 0o755)

	found := ScanPorts(home, []string{pathDir})
	names := map[string]string{}
	for _, f := range found {
		names[f.Name] = f.Family
	}
	if len(names) != 4 || names["helion"] != "Helion" || names["gzdoom"] != "ZDoom" || names["woof-doom"] != "MBF" || names["dsda-doom"] != "PrBoom" {
		t.Fatalf("found = %+v", found)
	}

	doc, err := Load("testdata/options.json") // already has dsda-doom, nugget-doom, uzdoom, woof-doom, nyan-doom
	if err != nil {
		t.Fatal(err)
	}
	before := len(doc.Engines())
	added := doc.AddEngines(found)
	if len(added) != 2 || added[0] != "gzdoom" || added[1] != "helion" {
		t.Fatalf("added = %v", added)
	}
	engs := doc.Engines()
	if len(engs) != before+2 || engs[len(engs)-1].Name != "helion" || engs[len(engs)-1].ID == "" {
		t.Fatalf("engines = %+v", engs)
	}
	if again := doc.AddEngines(found); len(again) != 0 {
		t.Fatalf("second add = %v", again)
	}
}
