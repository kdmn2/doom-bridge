package syncer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"doom-bridge/internal/config"
	"doom-bridge/internal/dwm"
	"doom-bridge/internal/state"
)

func zipOf(files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	return buf.Bytes()
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

type fake struct {
	files    map[string][]byte
	latest   map[string]*string
	failPkg  map[string]bool
	hits     map[string]int
	iwadHash string
}

func (f *fake) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(401)
				return
			}
			f.hits[r.URL.Path]++
			h(w, r)
		}
	}
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/api/v1/collections", auth(func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]any{"items": []any{
			map[string]any{"collectionId": "c1", "name": "Deck", "packageIds": []string{"p1", "p2", "p3", "p4"}},
		}, "nextCursor": nil})
	}))
	mux.HandleFunc("/api/v1/packages/", auth(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
		if f.failPkg[id] {
			w.WriteHeader(503)
			return
		}
		rels := []any{}
		if id == "p3" { // published but never marked latest
			rels = append(rels, map[string]any{"releaseId": "r3", "version": "1.0"})
		}
		js(w, map[string]any{"packageId": id, "title": "Map " + id, "authors": []string{"A", "B"},
			"summary": "sum " + id, "description": "desc " + id, "latestReleaseId": f.latest[id], "releases": rels})
	}))
	mux.HandleFunc("/api/v1/releases/", auth(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/releases/"), "/manifest")
		body := f.files["f_"+rel]
		var iwad any = map[string]any{"gameId": "doom2", "title": "DOOM II", "commercial": true, "trustedSha256": []string{f.iwadHash}}
		name := rel + ".wad"
		if rel == "r2" { // a zip wrapping a WAD, with no IWAD named
			iwad, name = nil, "r2.zip"
		}
		js(w, map[string]any{"rootReleaseId": rel, "iwad": iwad,
			"loadOrder": []any{map[string]any{"position": 0, "releaseId": rel, "fileId": "f_" + rel, "name": name,
				"role": "pwad", "size": len(body), "sha256": sum(body)}}})
	}))
	mux.HandleFunc("/api/v1/files/", auth(func(w http.ResponseWriter, r *http.Request) {
		body, ok := f.files[strings.TrimPrefix(r.URL.Path, "/api/v1/files/")]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write(body)
	}))
	return mux
}

func setup(t *testing.T) (Deps, *fake, string) {
	t.Helper()
	dir := t.TempDir()
	iwad := []byte("IWAD-DOOM2")
	iwadPath := filepath.Join(dir, "iwads", "DOOM2.WAD")
	os.MkdirAll(filepath.Dir(iwadPath), 0o755)
	os.WriteFile(iwadPath, iwad, 0o644)
	opts := map[string]any{
		"version": "2.0.8", "future_key": map[string]any{"keep": 12345678901234},
		"engines": map[string]any{"default_engine": "e1", "engine_list": []any{map[string]any{"id": "e1", "name": "UZDoom", "path": "/bin/uzdoom"}}},
		"IWADs":   map[string]any{"auto_update": false, "IWAD_list": []any{map[string]any{"name": "DOOM2.WAD", "path": iwadPath}}},
		"presets": []any{map[string]any{"name": "Mine", "selected_engine": "e1", "custom": true}},
	}
	b, _ := json.Marshal(opts)
	optPath := filepath.Join(dir, "options.json")
	os.WriteFile(optPath, b, 0o644)
	desc := filepath.Join(dir, "cdstate")
	os.MkdirAll(desc, 0o755)
	os.WriteFile(filepath.Join(desc, "descriptions.json"), []byte(`{"other.wad":{"title":"Keep me"}}`), 0o644)

	r1, r2 := "r1", "r2"
	f := &fake{
		files:    map[string][]byte{"f_r1": []byte("one-one-one"), "f_r2": zipOf(map[string]string{"x.wad": "WADBYTES", "x.txt": "info", "extra.wad": "e"}), "f_r3": []byte("three")},
		latest:   map[string]*string{"p1": &r1, "p2": &r2, "p3": nil, "p4": nil},
		failPkg:  map[string]bool{},
		hits:     map[string]int{},
		iwadHash: sum(iwad),
	}
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	cfg := &config.Config{ServerURL: srv.URL, Token: "tok", LibraryDir: filepath.Join(dir, "lib"), OptionsPath: optPath, CouchDoomStateDir: desc}
	cfg.ApplyDefaults()
	st, _ := state.Load(filepath.Join(dir, "data"))
	d := Deps{Cfg: cfg, Client: dwm.New(srv.URL, "tok"), State: st, IsRunning: func() bool { return false }}
	return d, f, dir
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSyncEndToEnd(t *testing.T) {
	d, f, _ := setup(t)
	res, err := Sync(context.Background(), d, []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Synced != 3 || res.Skipped != 1 {
		t.Fatalf("synced=%d skipped=%d warnings=%v", res.Synced, res.Skipped, res.Warnings)
	}
	opts := readJSON(t, d.Cfg.OptionsPath)
	if opts["future_key"] == nil {
		t.Fatal("unknown key was lost")
	}
	presets := opts["presets"].([]any)
	if len(presets) != 5 { // Mine, separator, 3 bridge presets
		t.Fatalf("presets: %v", presets)
	}
	if presets[0].(map[string]any)["custom"] != true {
		t.Fatal("user preset altered")
	}
	if sep := presets[1].(map[string]any); sep["separator"] != true || sep["name"] != "--- Deck ---" {
		t.Fatalf("group separator should carry the collection name: %v", sep)
	}
	p := presets[2].(map[string]any)
	wantSaves := filepath.Join(d.Cfg.LibraryDir, "saves", "p1")
	if got := p["alternative_paths"].(map[string]any)["save_dir"]; got != wantSaves {
		t.Fatalf("save_dir = %v, want %s", got, wantSaves)
	}
	if st, err := os.Stat(wantSaves); err != nil || !st.IsDir() {
		t.Fatalf("save folder not created: %v", err)
	}
	if p["name"] != "Map p1" || p["selected_engine"] != "e1" || !strings.HasSuffix(p["selected_IWAD"].(string), "DOOM2.WAD") {
		t.Fatalf("bad preset: %v", p)
	}
	mod := p["selected_mappacks"].([]any)[0].(string)
	if b, _ := os.ReadFile(mod); string(b) != "one-one-one" {
		t.Fatalf("file content %q", b)
	}
	desc := readJSON(t, filepath.Join(d.Cfg.CouchDoomStateDir, "descriptions.json"))
	if desc["other.wad"] == nil || desc["r1.wad"].(map[string]any)["author"] != "A, B" {
		t.Fatalf("descriptions: %v", desc)
	}
	// second run is idempotent and does not re-download
	before := f.hits["/api/v1/files/f_r1"]
	d.State, _ = state.Load(filepath.Join(filepath.Dir(d.Cfg.LibraryDir), "data"))
	if _, err := Sync(context.Background(), d, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	if f.hits["/api/v1/files/f_r1"] != before {
		t.Fatal("verified file was downloaded again")
	}
	if n := len(readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)); n != 5 {
		t.Fatalf("second sync changed preset count to %d", n)
	}
}

func TestTransientFailureKeepsPriorPreset(t *testing.T) {
	d, f, dir := setup(t)
	if _, err := Sync(context.Background(), d, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	d.State, _ = state.Load(filepath.Join(dir, "data"))
	f.failPkg["p1"] = true
	res, err := Sync(context.Background(), d, []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Synced != 2 {
		t.Fatalf("synced=%d", res.Synced)
	}
	if n := len(readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)); n != 5 {
		t.Fatalf("prior preset dropped on transient failure: %d presets", n)
	}
}

func TestUnselectingRemovesPresetsAndFiles(t *testing.T) {
	d, _, dir := setup(t)
	if _, err := Sync(context.Background(), d, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	d.State, _ = state.Load(filepath.Join(dir, "data"))
	d.DeleteFiles = true
	if _, err := Sync(context.Background(), d, nil); err != nil {
		t.Fatal(err)
	}
	if n := len(readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)); n != 1 { // Mine only: the emptied group and its separator are gone
		t.Fatalf("presets left: %d", n)
	}
	if _, err := os.Stat(filepath.Join(d.Cfg.LibraryDir, "releases", "r1")); err == nil {
		t.Fatal("files not removed")
	}
	desc := readJSON(t, filepath.Join(d.Cfg.CouchDoomStateDir, "descriptions.json"))
	if desc["r1.wad"] != nil || desc["other.wad"] == nil {
		t.Fatalf("descriptions: %v", desc)
	}
}

func TestRefusesWhileDoomRunnerRunning(t *testing.T) {
	d, _, _ := setup(t)
	d.IsRunning = func() bool { return true }
	before, _ := os.ReadFile(d.Cfg.OptionsPath)
	if _, err := Sync(context.Background(), d, []string{"c1"}); err == nil {
		t.Fatal("expected error")
	}
	after, _ := os.ReadFile(d.Cfg.OptionsPath)
	if string(before) != string(after) {
		t.Fatal("options.json modified")
	}
}

func TestMissingIWADSkipsPackage(t *testing.T) {
	d, f, _ := setup(t)
	f.iwadHash = sum([]byte("not-installed"))
	res, err := Sync(context.Background(), d, []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	// p2 names no IWAD and falls back to DOOM2.WAD; p1 and p3 name one that is not installed
	if res.Synced != 1 || len(res.Warnings) < 2 {
		t.Fatalf("res=%+v", res)
	}
}

func TestSplitLoadOrder(t *testing.T) {
	p := []string{"a", "b", "c"}
	cases := []struct {
		isMap     []bool
		maps, mod int
		after     bool
	}{
		{[]bool{true, true, true}, 3, 0, false},
		{[]bool{false, false, false}, 0, 3, false},
		{[]bool{true, false, false}, 1, 2, false},
		{[]bool{false, false, true}, 1, 2, true},
		{[]bool{true, false, true}, 0, 3, false}, // interleaved: all in mods, order kept
	}
	for i, c := range cases {
		maps, mods, after := splitLoadOrder(p, c.isMap)
		if len(maps) != c.maps || len(mods) != c.mod || after != c.after {
			t.Errorf("case %d: maps=%v mods=%v after=%v", i, maps, mods, after)
		}
	}
}

func TestZipUnpackedAndIwadFallback(t *testing.T) {
	d, _, _ := setup(t)
	if _, err := Sync(context.Background(), d, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	presets := readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)
	var p map[string]any
	for _, x := range presets {
		if m := x.(map[string]any); m["name"] == "Map p2" {
			p = m
		}
	}
	if p == nil {
		t.Fatal("preset for p2 missing")
	}
	wad := p["selected_mappacks"].([]any)[0].(string)
	if filepath.Base(wad) != "x.wad" || !strings.Contains(wad, "unpacked") {
		t.Fatalf("zip not unpacked: %s", wad)
	}
	if b, _ := os.ReadFile(wad); string(b) != "WADBYTES" {
		t.Fatalf("content %q", b)
	}
	if !strings.HasSuffix(p["selected_IWAD"].(string), "DOOM2.WAD") {
		t.Fatalf("IWAD fallback: %v", p["selected_IWAD"])
	}
	desc := readJSON(t, filepath.Join(d.Cfg.CouchDoomStateDir, "descriptions.json"))
	if desc["x.wad"] == nil {
		t.Fatalf("description should be keyed by the extracted wad: %v", desc)
	}
}

func TestSharedSavesLeavesSaveDirEmpty(t *testing.T) {
	d, _, _ := setup(t)
	d.Cfg.SharedSaves = true
	if _, err := Sync(context.Background(), d, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	p := readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)[2].(map[string]any)
	if got := p["alternative_paths"].(map[string]any)["save_dir"]; got != "" {
		t.Fatalf("save_dir = %v, want empty", got)
	}
}

func TestWarnsWhenCouchDoomReadsElsewhere(t *testing.T) {
	d, _, dir := setup(t)
	d.LocateCouchDoom = func() (string, string) { return "/opt/CouchDoom", filepath.Join(dir, "elsewhere", "state") }
	res, err := Sync(context.Background(), d, []string{"c1"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range res.Warnings {
		found = found || strings.Contains(w, "reads descriptions from")
	}
	if !found {
		t.Fatalf("no warning in %v", res.Warnings)
	}
}

func TestStandaloneSync(t *testing.T) {
	d, _, dir := setup(t)
	exe := filepath.Join(dir, "bin", "uzdoom")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("x"), 0o755)
	d.Cfg.Standalone = true
	d.Cfg.IWADDir = filepath.Join(dir, "iwads")
	d.Cfg.Ports = []config.Port{{Name: "uzdoom", Path: exe, Family: "ZDoom", Args: "+vid_preferbackend 3", Compat: "2"}}
	d.Cfg.Launch = config.Launch{ResX: 1280, ResY: 800, Prefix: "gamemoderun", PistolStart: true}
	d.IsRunning = func() bool { t.Fatal("DoomRunner check must be skipped in standalone mode"); return false }
	before, _ := os.ReadFile(d.Cfg.OptionsPath)

	if _, err := Sync(context.Background(), d, []string{"c1"}); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(d.Cfg.OptionsPath); string(after) != string(before) {
		t.Fatal("DoomRunnerPlus options.json was touched in standalone mode")
	}
	own := readJSON(t, d.Cfg.StandalonePath())
	presets := own["presets"].([]any)
	if len(presets) != 4 { // separator + 3 presets
		t.Fatalf("presets: %d", len(presets))
	}
	engines := own["engines"].(map[string]any)["engine_list"].([]any)
	if len(engines) != 1 || engines[0].(map[string]any)["name"] != "uzdoom" {
		t.Fatalf("engines: %v", engines)
	}
	if got := presets[1].(map[string]any)["selected_engine"]; got != engines[0].(map[string]any)["id"] {
		t.Fatalf("preset engine %v", got)
	}
	if !strings.Contains(presets[1].(map[string]any)["additional_args"].(string), "+vid_preferbackend 3") {
		t.Fatalf("port args missing: %v", presets[1])
	}
	if own["global_options"].(map[string]any)["cmd_prefix"] != "gamemoderun" {
		t.Fatal("launch prefix not applied")
	}
	if v := own["video_options"].(map[string]any); v["resolution_x"] != float64(1280) || v["resolution_y"] != float64(800) {
		t.Fatalf("video: %v", v)
	}
	if own["gameplay_options"].(map[string]any)["pistol_start"] != true || own["compatibility_options"].(map[string]any)["compat_mode"] != float64(2) {
		t.Fatalf("gameplay/compat: %v %v", own["gameplay_options"], own["compatibility_options"])
	}
	if _, err := os.Stat(filepath.Join(d.Cfg.LibraryDir, "launchers", "uzdoom.json")); err != nil {
		t.Fatalf("per-port launcher missing: %v", err)
	}
}

func TestStandaloneNeedsPortsAndIWADs(t *testing.T) {
	d, _, _ := setup(t)
	d.Cfg.Standalone = true
	if _, err := Sync(context.Background(), d, []string{"c1"}); err == nil || !strings.Contains(err.Error(), "source port") {
		t.Fatalf("err = %v", err)
	}
}
