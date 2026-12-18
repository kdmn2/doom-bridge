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

func TestSyncBuild(t *testing.T) {
	mod := zipOf(map[string]string{"maps/dukedc1.map": "MAP", "GAME.CON": "CON"})
	grp := []byte("DUKEGRP")
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("/api/v1/collections", func(w http.ResponseWriter, r *http.Request) {
		js(w, map[string]any{"items": []any{map[string]any{"collectionId": "c", "name": "C", "packageIds": []string{"dc", "bl", "q2"}}}})
	})
	mux.HandleFunc("/api/v1/packages/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
		fam := map[string]string{"dc": "build", "bl": "build", "q2": "quake2"}[id]
		js(w, map[string]any{"packageId": id, "family": fam, "title": "T " + id, "latestReleaseId": id})
	})
	mux.HandleFunc("/api/v1/releases/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/releases/"), "/manifest")
		if !strings.HasSuffix(r.URL.Path, "/manifest") {
			js(w, map[string]any{"releaseId": rel, "version": "1"})
			return
		}
		game, trusted := "duke3d", []string{sum(grp)}
		if rel == "bl" {
			game, trusted = "blood", nil
		}
		js(w, map[string]any{"rootReleaseId": rel, "family": "build", "layout": map[string]any{"model": "loadorder"},
			"iwad": map[string]any{"gameId": game, "title": game, "commercial": true, "family": "build", "trustedSha256": trusted},
			"loadOrder": []any{map[string]any{"position": 0, "releaseId": rel, "fileId": "f_" + rel, "name": rel + ".zip", "role": "mod",
				"size": len(mod), "sha256": sum(mod)}}})
	})
	mux.HandleFunc("/api/v1/files/", func(w http.ResponseWriter, r *http.Request) { w.Write(mod) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	t.Setenv("HOME", dir)
	data := filepath.Join(dir, "duke")
	os.MkdirAll(data, 0o755)
	os.WriteFile(filepath.Join(data, "DUKE3D.GRP"), grp, 0o644)
	cfg := &config.Config{ServerURL: srv.URL, Token: "tok", LibraryDir: filepath.Join(dir, "lib")}
	cfg.Settings("build").DataDirs = map[string]string{"duke3d": data}
	cfg.ApplyDefaults()
	st, _ := state.Load(filepath.Join(dir, "data"))
	d := Deps{Cfg: cfg, Client: bmm.New(srv.URL, "tok"), State: st}

	res, err := SyncBuild(context.Background(), d, []string{"c"})
	if err != nil {
		t.Fatal(err)
	}
	// dc is ready; bl needs Blood, which is not here; q2 is another game.
	if res.Synced != 1 || res.Skipped != 1 || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "BLOOD.RFF") {
		t.Fatalf("result %+v", res)
	}
	p := st.Build["dc"]
	if p.BaseGame != "duke3d" || len(p.Groups) != 1 || !strings.HasSuffix(p.Groups[0], "dc.zip") || p.Con != "GAME.CON" ||
		len(p.Maps) != 1 || p.Maps[0] != "maps/dukedc1.map" {
		t.Fatalf("state = %+v", p)
	}
	if sel := st.SelectedFor("build"); len(sel) != 1 {
		t.Fatalf("selection %v", sel)
	}
	// Nothing was unpacked: the ZIP is the only file of its release folder.
	if ents, _ := os.ReadDir(filepath.Dir(p.Groups[0])); len(ents) != 1 {
		t.Fatalf("release folder holds %d entries", len(ents))
	}
}
