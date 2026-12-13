package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadFixture(t *testing.T) *Doc {
	t.Helper()
	data, err := os.ReadFile("testdata/options.json") // a real DoomRunnerPlus 2.0.5 file from a Steam Deck
	if err != nil {
		t.Fatal(err)
	}
	iwadDir := t.TempDir()
	os.WriteFile(filepath.Join(iwadDir, "DOOM2.WAD"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(iwadDir, "notes.txt"), []byte("x"), 0o644)
	p := filepath.Join(t.TempDir(), "options.json")
	os.WriteFile(p, []byte(strings.ReplaceAll(string(data), "/home/deck/Documents/doom/iwad", iwadDir)), 0o644)
	doc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestDeckOptionsFile(t *testing.T) {
	doc := loadFixture(t)
	if id, _ := doc.PickEngine(""); id != "9517432F" { // default_engine empty: the ZDoom-family port, not dsda-doom
		t.Fatalf("engine %q", id)
	}
	if id, _ := doc.PickEngine("Nugget-Doom"); id != "23C4D70C" {
		t.Fatalf("named engine %q", id)
	}
	if n := len(doc.IWADs()); n != 1 { // folder scan keeps only game files
		t.Fatalf("iwads %d", n)
	}
	p := NewPreset("X", "9517432F", "/i/DOOM2.WAD", []string{"/m/x.wad"}, []string{"/m/y.deh"}, false)
	doc.FillStorage(p)
	doc.InheritDefaults([]string{"Doom Bridge"}, p)
	if p["compatibility_options"] != nil || p["gameplay_options"] != nil {
		t.Fatal("options are global in this file and must not be written per preset")
	}
	if p["use_gamescope"] != true {
		t.Fatal("gamescope setting not inherited from the user's presets")
	}
	doc.ReplaceBlock("Doom Bridge", []map[string]any{p})
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(doc.Path)
	for _, want := range []string{`"port": 5029`, `"cacowards_expanded_nodes"`, `"ui_scale": 1.5`, `"selected_config": "dotb.cfg"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("lost %s", want)
		}
	}
	var out struct{ Presets []map[string]any }
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Presets) != 4 || out.Presets[2]["separator"] != true || out.Presets[3]["name"] != "X" {
		t.Fatalf("presets: %v", out.Presets)
	}
	if out.Presets[0]["name"] != "Default" || out.Presets[1]["name"] != "Default - clone" {
		t.Fatal("user presets reordered")
	}
	doc.ReplaceBlock("Doom Bridge", nil)
	if names := doc.BlockNames("Doom Bridge"); len(names) != 0 {
		t.Fatalf("block not emptied: %v", names)
	}
}

func TestFillStoragePerPreset(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "o.json")
	os.WriteFile(p, []byte(`{"options_storage":{"compat_opts":2,"gameplay_opts":2},
	  "presets":[{"name":"A","gameplay_options":{"turbo":7}}]}`), 0o644)
	doc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	pr := NewPreset("X", "e", "", nil, nil, false)
	doc.FillStorage(pr)
	if pr["compatibility_options"] == nil {
		t.Fatal("compat default missing")
	}
	if g, _ := pr["gameplay_options"].(map[string]any); g == nil || g["turbo"].(json.Number).String() != "7" {
		t.Fatalf("gameplay block not copied: %v", pr["gameplay_options"])
	}
}

func TestEnginePickIgnoresBrowserAndRejectsUnknownName(t *testing.T) {
	p := filepath.Join(t.TempDir(), "o.json")
	os.WriteFile(p, []byte(`{"engines":{"default_engine":"","engine_list":[
	  {"id":"A","name":"helium","path":"/x/helium.appimage","family":"ZDoom"},
	  {"id":"B","name":"nugget","path":"/x/nugget","family":"MBF"},
	  {"id":"C","name":"uzdooom","path":"/x/uzdoom","family":"ZDoom"}]}}`), 0o644)
	doc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := doc.PickEngine(""); err != nil || id != "C" {
		t.Fatalf("auto pick %q %v (must not choose the browser)", id, err)
	}
	if _, err := doc.PickEngine("uzdoom"); err == nil || !strings.Contains(err.Error(), "uzdooom") {
		t.Fatalf("unknown name must fail and list engines: %v", err)
	}
	if id, _ := doc.PickEngine("c"); id != "C" {
		t.Fatalf("by id: %q", id)
	}
}

func TestReplaceGroups(t *testing.T) {
	doc := loadFixture(t)
	a := map[string]any{"name": "A"}
	b := map[string]any{"name": "B"}
	titles := doc.ReplaceGroups(nil, []Group{{"best", []map[string]any{a}}, {"empty", nil}, {"more", []map[string]any{b}}})
	if len(titles) != 2 || titles[0] != "best" || titles[1] != "more" {
		t.Fatalf("titles %v", titles)
	}
	// Second pass: our blocks are replaced, and a user separator of the same name is not touched.
	titles = doc.ReplaceGroups([]string{"best", "more"}, []Group{{"more", []map[string]any{b}}})
	if len(titles) != 1 || titles[0] != "more" || len(doc.BlockNames("best")) != 0 {
		t.Fatalf("second pass %v %v", titles, doc.BlockNames("best"))
	}
	titles = doc.ReplaceGroups(nil, []Group{{"more", []map[string]any{a}}})
	if titles[0] != "more (Doom Bridge)" {
		t.Fatalf("collision %v", titles)
	}
}

func TestDetectEngines(t *testing.T) {
	engines, auto, err := DetectEngines("testdata/options.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(engines) != 5 || engines[2].Name != "uzdoom" {
		t.Fatalf("engines = %+v", engines)
	}
	if auto != "uzdoom" {
		t.Fatalf("auto = %q", auto)
	}
	if _, _, err := DetectEngines("testdata/missing.json"); err == nil {
		t.Fatal("expected error")
	}
}
