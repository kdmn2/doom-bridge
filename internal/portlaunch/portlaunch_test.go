package portlaunch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"doom-bridge/internal/config"
	"doom-bridge/internal/runner"
)

func writeOptions(t *testing.T, dir string, absolute bool, enginePaths map[string]string) string {
	t.Helper()
	var engines []any
	for _, name := range []string{"uzdoom", "dsda-doom", "gone"} {
		engines = append(engines, map[string]any{"id": "id-" + name, "name": name, "path": enginePaths[name], "family": "ZDoom"})
	}
	opts := map[string]any{
		"use_absolute_paths": absolute,
		"engines":            map[string]any{"engine_list": engines},
		"presets": []any{
			map[string]any{"name": "Mine", "selected_engine": "id-dsda-doom"},
			map[string]any{"separator": true, "name": "--- Deck ---"},
			map[string]any{"name": "Map A", "selected_engine": "id-uzdoom"},
		},
	}
	b, _ := json.Marshal(opts)
	p := filepath.Join(dir, "options.json")
	os.WriteFile(p, b, 0o644)
	return p
}

func TestUpdateWritesPerEngineCopies(t *testing.T) {
	dir := t.TempDir()
	bin := func(n string) string {
		p := filepath.Join(dir, "bin", n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o755)
		return p
	}
	main := writeOptions(t, dir, true, map[string]string{"uzdoom": bin("uzdoom"), "dsda-doom": bin("dsda-doom"), "gone": filepath.Join(dir, "missing")})
	doc, err := runner.Load(main)
	if err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "lib")
	state := filepath.Join(dir, "state")
	os.MkdirAll(state, 0o755)
	os.WriteFile(filepath.Join(state, "settings.ini"), []byte("[added_launchers]\nitems =\n"), 0o644)
	os.MkdirAll(filepath.Join(lib, "launchers", "oldlayout"), 0o755)
	os.WriteFile(filepath.Join(lib, "launchers", "oldlayout", "options.json"), []byte("{}"), 0o644)
	os.WriteFile(filepath.Join(lib, "launchers", "stale.json"), []byte("{}"), 0o644)

	res, err := Update(doc, config.Config{LibraryDir: lib, CouchDoomStateDir: state}, []string{"Deck"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Written) != 2 || res.Note != "" || len(res.Removed) != 2 {
		t.Fatalf("result = %+v", res)
	}
	var got map[string]any
	b, _ := os.ReadFile(filepath.Join(lib, "launchers", "dsda-doom.json"))
	json.Unmarshal(b, &got)
	presets := got["presets"].([]any)
	if presets[0].(map[string]any)["selected_engine"] != "id-dsda-doom" {
		t.Fatal("own preset changed")
	}
	if presets[2].(map[string]any)["selected_engine"] != "id-dsda-doom" {
		t.Fatalf("bridge preset not switched: %v", presets[2])
	}
	if len(res.Skipped) != 1 || !strings.HasPrefix(res.Skipped[0], "gone: not found at ") {
		t.Fatalf("skipped = %v", res.Skipped)
	}
	if _, err := os.Stat(filepath.Join(lib, "launchers", "gone.json")); err == nil {
		t.Fatal("copy written for an engine that is not installed")
	}
	ini, _ := os.ReadFile(filepath.Join(state, "settings.ini"))
	if !strings.Contains(string(ini), "doomrunner|"+filepath.Join(lib, "launchers", "uzdoom.json")) {
		t.Fatalf("not registered:\n%s", ini)
	}
	// The main file is untouched.
	var orig map[string]any
	mb, _ := os.ReadFile(main)
	json.Unmarshal(mb, &orig)
	if orig["presets"].([]any)[2].(map[string]any)["selected_engine"] != "id-uzdoom" {
		t.Fatal("main options.json was modified")
	}
}

func TestRelativePathsRefused(t *testing.T) {
	dir := t.TempDir()
	doc, _ := runner.Load(writeOptions(t, dir, false, nil))
	if _, err := Update(doc, config.Config{LibraryDir: filepath.Join(dir, "lib")}, nil); err == nil {
		t.Fatal("expected an error for relative paths")
	}
}

func TestProgramProblem(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "ok")
	os.WriteFile(exe, []byte("x"), 0o755)
	plain := filepath.Join(dir, "plain")
	os.WriteFile(plain, []byte("x"), 0o644)
	link := filepath.Join(dir, "link")
	os.Symlink(filepath.Join(dir, "nowhere"), link)
	for path, wantSub := range map[string]string{
		exe: "", "": "no program", plain: "not executable", dir: "folder", link: "not found", filepath.Join(dir, "x"): "not found",
	} {
		got := runner.ProgramProblem(path)
		if (wantSub == "") != (got == "") || !strings.Contains(got, wantSub) {
			t.Errorf("ProgramProblem(%q) = %q, want %q", path, got, wantSub)
		}
	}
}

func TestApplyOverridesPerPort(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "uzdoom")
	os.WriteFile(exe, []byte("x"), 0o755)
	doc, _ := runner.Load(writeOptions(t, dir, true, map[string]string{"uzdoom": exe, "dsda-doom": exe, "gone": exe}))
	cfg := config.Config{
		LibraryDir: filepath.Join(dir, "lib"),
		Launch:     config.Launch{ResX: 1280, FastMonsters: true, Env: "A=1"},
		Ports: []config.Port{
			{Name: "uzdoom", Args: "+x 1", Compat: "3"},
			{Name: "dsda-doom", Hidden: true},
		},
	}
	res, err := Update(doc, cfg, []string{"Deck"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Written) != 2 { // uzdoom and gone; dsda-doom is hidden
		t.Fatalf("written = %v", res.Written)
	}
	if _, err := os.Stat(filepath.Join(cfg.LibraryDir, "launchers", "dsda-doom.json")); err == nil {
		t.Fatal("hidden port got a launcher")
	}
	var got map[string]any
	b, _ := os.ReadFile(filepath.Join(cfg.LibraryDir, "launchers", "uzdoom.json"))
	json.Unmarshal(b, &got)
	preset := got["presets"].([]any)[2].(map[string]any)
	if preset["additional_args"] != "+x 1" {
		t.Fatalf("args: %v", preset)
	}
	if got["video_options"].(map[string]any)["resolution_x"] != float64(1280) || got["compatibility_options"].(map[string]any)["compat_mode"] != float64(3) {
		t.Fatalf("options: %v %v", got["video_options"], got["compatibility_options"])
	}
	if got["global_options"].(map[string]any)["env_vars"].(map[string]any)["A"] != "1" {
		t.Fatalf("global env: %v", got["global_options"])
	}
}
