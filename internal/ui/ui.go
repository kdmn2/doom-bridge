// Package ui serves the small local web page used to pick collections and run a sync.
package ui

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"fps-bridge/internal/config"
	"fps-bridge/internal/ctl"
	"fps-bridge/internal/syncer"
)

//go:embed index.html
var indexHTML []byte

// Server is the web page, a thin layer over the shared controller.
type Server struct {
	Ctl *ctl.Controller
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/state", s.getState)
	mux.HandleFunc("GET /api/collections", s.getCollections)
	mux.HandleFunc("POST /api/config", s.postConfig)
	mux.HandleFunc("POST /api/sync", s.postSync)
	mux.HandleFunc("POST /api/cancel", s.postCancel)
	mux.HandleFunc("POST /api/game", s.postGame)
	mux.HandleFunc("POST /api/quake/scan", s.postQuakeScan)
	return guard(mux)
}

// guard blocks DNS-rebinding and cross-site requests: this server drives file writes.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "[::1]" && host != "::1" {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
					http.Error(w, "forbidden origin", http.StatusForbidden)
					return
				}
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) getState(w http.ResponseWriter, r *http.Request) {
	cfg := s.Ctl.Config()
	writeJSON(w, 200, map[string]any{
		"config": map[string]any{
			"server_url":          cfg.ServerURL,
			"token_set":           cfg.Token != "",
			"engine":              cfg.Engine,
			"default_iwad":        cfg.DefaultIWAD,
			"library_dir":         cfg.LibraryDir,
			"options_path":        cfg.OptionsPath,
			"couchdoom_state_dir": cfg.CouchDoomStateDir,
			"quake_basedir":       cfg.Quake.BaseDir,
			"quake_port":          cfg.Quake.Port,
			"quake_args":          cfg.Quake.Args,
		},
		"game": config.ParseGame(cfg.Game),
		"quake": map[string]any{
			"basedirs": s.Ctl.QuakeBaseDirs(),
			"ports":    quakePorts(cfg),
		},
		"selected": s.Ctl.Selected(),
		"job":      s.Ctl.Job(),
	})
}

func (s *Server) getCollections(w http.ResponseWriter, r *http.Request) {
	cols, err := s.Ctl.Collections(r.Context())
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	type item struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Count       int    `json:"count"`
	}
	out := make([]item, 0, len(cols))
	for _, col := range cols {
		out = append(out, item{col.CollectionID, col.Name, col.Description, len(col.PackageIDs)})
	}
	writeJSON(w, 200, out)
}

func (s *Server) postConfig(w http.ResponseWriter, r *http.Request) {
	var raw map[string]*string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&raw); err != nil {
		fail(w, 400, err)
		return
	}
	err := s.Ctl.Update(func(c *config.Config) {
		set := func(key string, dst *string) {
			if v := raw[key]; v != nil {
				*dst = strings.TrimSpace(*v)
			}
		}
		set("server_url", &c.ServerURL)
		if v := raw["token"]; v != nil && strings.TrimSpace(*v) != "" { // empty keeps the saved token
			c.Token = strings.TrimSpace(*v)
		}
		set("engine", &c.Engine)
		set("default_iwad", &c.DefaultIWAD)
		set("library_dir", &c.LibraryDir)
		set("options_path", &c.OptionsPath)
		set("couchdoom_state_dir", &c.CouchDoomStateDir)
		set("quake_basedir", &c.Quake.BaseDir)
		set("quake_port", &c.Quake.Port)
		set("quake_args", &c.Quake.Args)
	})
	if err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) postSync(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Selected    []string `json:"selected"`
		DeleteFiles bool     `json:"delete_files"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		fail(w, 400, err)
		return
	}
	if err := s.Ctl.Start(in.Selected, in.DeleteFiles); err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, 202, map[string]bool{"started": true})
}

func (s *Server) postCancel(w http.ResponseWriter, r *http.Request) {
	s.Ctl.Cancel()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// quakePorts lists the configured Quake ports for the page: label and whether it can start.
func quakePorts(cfg config.Config) []map[string]any {
	out := []map[string]any{}
	for _, p := range cfg.Quake.Ports {
		out = append(out, map[string]any{"label": p.Label(), "problem": p.Problem()})
	}
	return out
}

func (s *Server) postGame(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Game string `json:"game"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
		fail(w, 400, err)
		return
	}
	if config.ParseGame(in.Game) != in.Game || syncer.ForGame(in.Game) == nil {
		fail(w, 400, errors.New("game must be doom, quake, quake2, halflife or build"))
		return
	}
	if s.Ctl.Job().Running {
		fail(w, http.StatusConflict, errors.New("a sync is running"))
		return
	}
	if err := s.Ctl.SetGame(in.Game); err != nil {
		fail(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"game": in.Game, "selected": s.Ctl.Selected()})
}

func (s *Server) postQuakeScan(w http.ResponseWriter, r *http.Request) {
	added, err := s.Ctl.ScanQuakePorts()
	if err != nil {
		fail(w, 500, err)
		return
	}
	if added == nil {
		added = []string{}
	}
	writeJSON(w, 200, map[string]any{"added": added})
}
