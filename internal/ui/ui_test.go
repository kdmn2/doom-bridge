package ui

import (
	"doom-bridge/internal/config"
	"doom-bridge/internal/ctl"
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
