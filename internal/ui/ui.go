// Package ui serves the small local web page used to pick collections and run a sync.
package ui

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"doom-bridge/internal/config"
	"doom-bridge/internal/dwm"
	"doom-bridge/internal/state"
	"doom-bridge/internal/syncer"
)

//go:embed index.html
var indexHTML []byte

type Server struct {
	CfgPath string
	Cfg     *config.Config

	mu     sync.Mutex
	job    jobState
	cancel context.CancelFunc
}

type jobState struct {
	Running  bool     `json:"running"`
	Finished bool     `json:"finished"`
	Log      []string `json:"log"`
	Done     int64    `json:"done"`
	Total    int64    `json:"total"`
	Error    string   `json:"error,omitempty"`
	Synced   int      `json:"synced"`
	Skipped  int      `json:"skipped"`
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
	s.mu.Lock()
	defer s.mu.Unlock()
	st, _ := state.Load(config.DataDir())
	var sel []string
	if st != nil {
		sel = st.Selected
	}
	writeJSON(w, 200, map[string]any{
		"config": map[string]any{
			"server_url":          s.Cfg.ServerURL,
			"token_set":           s.Cfg.Token != "",
			"engine":              s.Cfg.Engine,
			"library_dir":         s.Cfg.LibraryDir,
			"options_path":        s.Cfg.OptionsPath,
			"couchdoom_state_dir": s.Cfg.CouchDoomStateDir,
		},
		"selected": sel,
		"job":      s.job,
	})
}

func (s *Server) client() (*dwm.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Cfg.ServerURL == "" || s.Cfg.Token == "" {
		return nil, errors.New("set the server URL and token in Settings first")
	}
	return dwm.New(s.Cfg.ServerURL, s.Cfg.Token), nil
}

func (s *Server) getCollections(w http.ResponseWriter, r *http.Request) {
	c, err := s.client()
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	cols, err := c.Collections(r.Context())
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
	s.mu.Lock()
	defer s.mu.Unlock()
	set := func(key string, dst *string) {
		if v := raw[key]; v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set("server_url", &s.Cfg.ServerURL)
	if v := raw["token"]; v != nil && strings.TrimSpace(*v) != "" { // empty keeps the saved token
		s.Cfg.Token = strings.TrimSpace(*v)
	}
	set("engine", &s.Cfg.Engine)
	set("library_dir", &s.Cfg.LibraryDir)
	set("options_path", &s.Cfg.OptionsPath)
	set("couchdoom_state_dir", &s.Cfg.CouchDoomStateDir)
	s.Cfg.ApplyDefaults()
	if err := s.Cfg.Save(s.CfgPath); err != nil {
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
	if err := s.Start(in.Selected, in.DeleteFiles); err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, 202, map[string]bool{"started": true})
}

func (s *Server) postCancel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// Start begins a sync in the background; it fails if one is already running.
func (s *Server) Start(selected []string, deleteFiles bool) error {
	s.mu.Lock()
	if s.job.Running {
		s.mu.Unlock()
		return errors.New("a sync is already running")
	}
	st, err := state.Load(config.DataDir())
	if err != nil {
		s.mu.Unlock()
		return err
	}
	cfgCopy := *s.Cfg
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.job = jobState{Running: true}
	s.mu.Unlock()

	go func() {
		defer cancel()
		deps := syncer.Deps{
			Cfg: &cfgCopy, Client: dwm.New(cfgCopy.ServerURL, cfgCopy.Token), State: st, DeleteFiles: deleteFiles,
			Log: func(m string) {
				s.mu.Lock()
				s.job.Log = append(s.job.Log, m)
				s.mu.Unlock()
			},
			Progress: func(n int64) {
				s.mu.Lock()
				s.job.Done += n
				s.mu.Unlock()
			},
			Total: func(n int64) {
				s.mu.Lock()
				s.job.Total = n
				s.mu.Unlock()
			},
		}
		res, err := syncer.Sync(ctx, deps, selected)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.job.Running, s.job.Finished = false, true
		if res != nil {
			s.job.Synced, s.job.Skipped = res.Synced, res.Skipped
		}
		if err != nil {
			s.job.Error = err.Error()
		}
	}()
	return nil
}

// Snapshot returns a copy of the current job state.
func (s *Server) Snapshot() jobState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.job
}
