package ui

import (
	"fps-bridge/internal/config"
	"fps-bridge/internal/ctl"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(h http.Handler, method, host, ct, origin string) int {
	r := httptest.NewRequest(method, "http://"+host+"/api/cancel", strings.NewReader("{}"))
	r.Host = host
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestGuard(t *testing.T) {
	h := (&Server{Ctl: ctl.New("/nonexistent/config.json", &config.Config{})}).Handler()
	if c := do(h, "POST", "127.0.0.1:8765", "application/json", ""); c != 200 {
		t.Fatalf("same-origin local post: %d", c)
	}
	if c := do(h, "POST", "evil.example", "application/json", ""); c != 403 {
		t.Fatalf("rebinding host: %d", c)
	}
	if c := do(h, "POST", "127.0.0.1:8765", "application/json", "http://evil.example"); c != 403 {
		t.Fatalf("cross origin: %d", c)
	}
	if c := do(h, "POST", "127.0.0.1:8765", "text/plain", ""); c != 415 {
		t.Fatalf("non-json: %d", c)
	}
}

func TestConfigPerGameKeys(t *testing.T) {
	dir := t.TempDir()
	c := ctl.New(dir+"/config.json", &config.Config{})
	h := (&Server{Ctl: c}).Handler()
	body := `{"quake2.basedir":" /games/q2 ","build.data.duke3d":"/games/duke","build.data.nope":"/x","build.port":"Raze","hidden_games":"halflife,bogus","doom.basedir":"/ignored"}`
	r := httptest.NewRequest("POST", "http://127.0.0.1:1/api/config", strings.NewReader(body))
	r.Host = "127.0.0.1:1"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	cfg := c.Config()
	b := cfg.For(config.GameBuild)
	if cfg.For(config.GameQuake2).BaseDir != "/games/q2" || b.DataDirs["duke3d"] != "/games/duke" || len(b.DataDirs) != 1 ||
		b.Port != "Raze" || cfg.Shown(config.GameHalfLife) || len(cfg.HiddenGames) != 1 {
		t.Fatalf("config = %+v %+v", cfg, b)
	}
}
