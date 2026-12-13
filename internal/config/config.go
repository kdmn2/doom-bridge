// Package config loads and saves doom-bridge's own settings.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/couchdoom"
	"doom-bridge/internal/fsutil"
)

type Config struct {
	ServerURL         string `json:"server_url"`          // e.g. http://192.168.1.10:8080
	Token             string `json:"token"`               // read-only API bearer token
	LibraryDir        string `json:"library_dir"`         // where downloaded files live
	OptionsPath       string `json:"options_path"`        // DoomRunnerPlus options.json that couch-doom reads
	CouchDoomStateDir string `json:"couchdoom_state_dir"` // folder holding couch-doom's descriptions.json
	CouchDoomPath     string `json:"couchdoom_path"`      // couch-doom program the Open button starts
	PortLaunchers     bool   `json:"port_launchers"`      // list one couch-doom launcher entry per source port
	SharedSaves       bool   `json:"shared_saves"`        // true: all maps share the engine's save folder
	DefaultIWAD       string `json:"default_iwad"`        // IWAD file name used when a map names none; empty = DOOM2.WAD
	Engine            string `json:"engine"`              // engine name or id for new presets; empty = automatic
	Listen            string `json:"listen"`              // local UI address
	Section           string `json:"preset_section"`      // separator title that owns bridge presets
}

// DefaultPath is where the config lives unless --config says otherwise.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(fsutil.Home(), ".config")
	}
	return filepath.Join(dir, "doom-bridge", "config.json")
}

// DataDir is where doom-bridge keeps its own state.
func DataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "doom-bridge")
	}
	return filepath.Join(fsutil.Home(), ".local", "share", "doom-bridge")
}

// Load reads path; a missing file yields defaults.
func Load(path string) (*Config, error) {
	c := &Config{}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, c); err != nil {
			return nil, err
		}
	}
	c.ApplyDefaults()
	return c, nil
}

// Save writes the config with owner-only permissions (it holds the token).
func (c *Config) Save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

func (c *Config) ApplyDefaults() {
	home := fsutil.Home()
	c.ServerURL = strings.TrimRight(strings.TrimSpace(c.ServerURL), "/")
	if c.LibraryDir == "" {
		c.LibraryDir = filepath.Join(home, "Games", "doom-bridge")
	}
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8765"
	}
	if c.Section == "" {
		c.Section = "Doom Bridge"
	}
	if c.OptionsPath == "" {
		for _, p := range []string{
			filepath.Join(home, ".local/share/DoomRunner/options.json"),
			filepath.Join(home, ".var/app/io.github.Youda008.DoomRunner/data/DoomRunner/options.json"),
			filepath.Join(home, ".var/app/io.github.Youda008.DoomRunner/.local/share/DoomRunner/options.json"),
		} {
			if fsutil.Exists(p) {
				c.OptionsPath = p
				break
			}
		}
	}
	if c.CouchDoomStateDir == "" || c.CouchDoomPath == "" || !fsutil.Exists(c.CouchDoomPath) {
		exe, state := couchdoom.Locate(home, filepath.SplitList(os.Getenv("PATH")))
		if c.CouchDoomPath == "" || !fsutil.Exists(c.CouchDoomPath) {
			c.CouchDoomPath = exe
		}
		if c.CouchDoomStateDir == "" {
			c.CouchDoomStateDir = state
		}
	}
}
