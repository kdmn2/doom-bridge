package syncer

import (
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
			map[string]any{"collectionId": "c1", "name": "Deck", "packageIds": []string{"p1", "p2", "p3"}},
		}, "nextCursor": nil})
	}))
	mux.HandleFunc("/api/v1/packages/", auth(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
		if f.failPkg[id] {
			w.WriteHeader(503)
			return
		}
		js(w, map[string]any{"packageId": id, "title": "Map " + id, "authors": []string{"A", "B"},
			"summary": "sum " + id, "description": "desc " + id, "latestReleaseId": f.latest[id]})
	}))
	mux.HandleFunc("/api/v1/releases/", auth(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/releases/"), "/manifest")
		body := f.files["f_"+rel]
		js(w, map[string]any{"rootReleaseId": rel,
			"iwad": map[string]any{"gameId": "doom2", "title": "DOOM II", "commercial": true, "trustedSha256": []string{f.iwadHash}},
			"loadOrder": []any{map[string]any{"position": 0, "releaseId": rel, "fileId": "f_" + rel, "name": rel + ".wad",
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
		files:    map[string][]byte{"f_r1": []byte("one-one-one"), "f_r2": []byte("two"), "f_r3": []byte("three")},
		latest:   map[string]*string{"p1": &r1, "p2": &r2, "p3": nil},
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
	if res.Synced != 2 || res.Skipped != 1 {
		t.Fatalf("synced=%d skipped=%d warnings=%v", res.Synced, res.Skipped, res.Warnings)
	}
	opts := readJSON(t, d.Cfg.OptionsPath)
	if opts["future_key"] == nil {
		t.Fatal("unknown key was lost")
	}
	presets := opts["presets"].([]any)
	if len(presets) != 4 { // Mine, separator, 2 bridge presets
		t.Fatalf("presets: %v", presets)
	}
	if presets[0].(map[string]any)["custom"] != true {
		t.Fatal("user preset altered")
	}
	p := presets[2].(map[string]any)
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
	if n := len(readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)); n != 4 {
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
	if res.Synced != 1 {
		t.Fatalf("synced=%d", res.Synced)
	}
	if n := len(readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)); n != 4 {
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
	if n := len(readJSON(t, d.Cfg.OptionsPath)["presets"].([]any)); n != 2 { // Mine + empty separator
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
	if res.Synced != 0 || len(res.Warnings) == 0 {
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
