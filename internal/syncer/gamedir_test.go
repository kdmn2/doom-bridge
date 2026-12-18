package syncer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fps-bridge/internal/bmm"
	"fps-bridge/internal/config"
	"fps-bridge/internal/state"
)

// A Quake II sync installs Quake II packages only, uses the layout block and the base game's
// folder and identifying file from the server, warns about families it does not know, and leaves
// Quake installs alone.
func TestSyncGameDirQuake2(t *testing.T) {
	zaero := zipOf(map[string]string{"zaero/pak0.pak": "ZPAK", "zaero/maps/zbase1.bsp": "MAP"})
	pak0 := []byte("Q2PAK0")
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("/api/v1/collections", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]any{"items": []any{map[string]any{"collectionId": "c", "name": "C", "packageIds": []string{"zaero", "future", "q1"}}}})
	})
	mux.HandleFunc("/api/v1/packages/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
		fam := map[string]string{"zaero": "quake2", "future": "unreal", "q1": "quake"}[id]
		js(w, map[string]any{"packageId": id, "family": fam, "title": "T " + id, "latestReleaseId": id})
	})
	mux.HandleFunc("/api/v1/releases/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/releases/"), "/manifest")
		if !strings.HasSuffix(r.URL.Path, "/manifest") {
			js(w, map[string]any{"releaseId": rel, "version": "1"})
			return
		}
		js(w, map[string]any{"rootReleaseId": rel, "family": "quake2",
			"layout": map[string]any{"model": "gamedir", "gamedir": "zaero", "startMap": "zbase1"},
			"iwad": map[string]any{"gameId": "quake2", "title": "Quake II", "commercial": true, "family": "quake2",
				"baseDir": "baseq2", "identFile": "pak0.pak", "trustedSha256": []string{sum(pak0)}},
			"loadOrder": []any{map[string]any{"position": 0, "releaseId": rel, "fileId": "f_z", "name": "zaero.zip", "role": "mod",
				"size": len(zaero), "sha256": sum(zaero), "archiveRoot": "zaero"}}})
	})
	mux.HandleFunc("/api/v1/files/", func(w http.ResponseWriter, r *http.Request) { w.Write(zaero) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	base := filepath.Join(dir, "Quake 2")
	os.MkdirAll(filepath.Join(base, "baseq2"), 0o755)
	os.WriteFile(filepath.Join(base, "baseq2", "pak0.pak"), pak0, 0o644)
	cfg := &config.Config{ServerURL: srv.URL, Token: "tok", LibraryDir: filepath.Join(dir, "lib")}
	cfg.Settings("quake2").BaseDir = base
	cfg.ApplyDefaults()
	st, _ := state.Load(filepath.Join(dir, "data"))
	st.Quake["q1"] = state.QuakePackage{Title: "Quake one", BaseDir: "/elsewhere", Gamedir: "ad"}
	d := Deps{Cfg: cfg, Client: bmm.New(srv.URL, "tok"), State: st}

	res, err := SyncGameDir(context.Background(), d, "quake2", []string{"c"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Synced != 1 {
		t.Fatalf("result %+v", res)
	}
	if got := read(t, filepath.Join(base, "zaero", "maps", "zbase1.bsp")); got != "MAP" {
		t.Fatalf("map = %q", got)
	}
	z := st.Quake["zaero"]
	if z.Game != "quake2" || z.Gamedir != "zaero" || z.StartMap != "zbase1" || z.BaseGame != "quake2" {
		t.Fatalf("state = %+v", z)
	}
	if q1, ok := st.Quake["q1"]; !ok || q1.Gamedir != "ad" {
		t.Fatalf("Quake install touched: %+v", st.Quake)
	}
	if sel := st.SelectedFor("quake2"); len(sel) != 1 || len(st.QuakeSelected) != 0 {
		t.Fatalf("selections: quake2 %v quake %v", sel, st.QuakeSelected)
	}

	// Doom sync names the family it cannot handle.
	dres, err := Sync(context.Background(), d, []string{"c"})
	if err == nil {
		found := false
		for _, w := range dres.Warnings {
			found = found || strings.Contains(w, "unreal")
		}
		if !found {
			t.Fatalf("no warning about the unknown family: %+v", dres.Warnings)
		}
	}
}
