// Package state remembers what fps-bridge installed so it can update and clean up.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"fps-bridge/internal/fsutil"
)

// Package is one synced package: its preset and the files it brought.
type Package struct {
	ReleaseID string         `json:"release_id"`
	Preset    map[string]any `json:"preset"`
	DescKey   string         `json:"desc_key,omitempty"` // file name used in couch-doom descriptions.json
	Dirs      []string       `json:"dirs"`               // library directories used by this package
}

// SaveBase is what the last successful save sync agreed on for one file.
type SaveBase struct {
	Version      int64  `json:"version"`
	SHA256       string `json:"sha256"`
	ConflictSHA  string `json:"conflict_sha,omitempty"`  // server hash saved as a conflict copy
	ConflictFile string `json:"conflict_file,omitempty"` // where that copy is
}

// QuakePackage is one Quake package installed as a gamedir in the Quake base folder.
type QuakePackage struct {
	Title     string   `json:"title"`
	ReleaseID string   `json:"release_id"`
	BaseDir   string   `json:"basedir"`             // Quake base folder it was installed into
	Gamedir   string   `json:"gamedir"`             // folder below BaseDir
	BaseGame  string   `json:"base_game,omitempty"` // base game slug: quake, hipnotic, rogue
	StartMap  string   `json:"start_map,omitempty"`
	Files     []string `json:"files"` // installed files, slash-separated, relative to the gamedir
	Dirs      []string `json:"dirs"`  // download cache folders used by this package
}

type State struct {
	Saves map[string]SaveBase `json:"saves,omitempty"` // by "scope|path"
	// SavesSpace is the saves API device Saves belong to; "" = the device's own id (state
	// written before the shared space existed).
	SavesSpace string             `json:"saves_space,omitempty"`
	Selected   []string           `json:"selected_collections"`
	Groups     []string           `json:"groups,omitempty"` // separator titles fps-bridge owns in options.json
	Packages   map[string]Package `json:"packages"`         // by packageId
	// Quake mode keeps its own choice of collections and its own installs.
	QuakeSelected []string                `json:"quake_selected_collections,omitempty"`
	Quake         map[string]QuakePackage `json:"quake_packages,omitempty"` // by packageId
	path          string
}

func Load(dir string) (*State, error) {
	s := &State{Packages: map[string]Package{}, Quake: map[string]QuakePackage{}, path: filepath.Join(dir, "state.json")}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	if s.Packages == nil {
		s.Packages = map[string]Package{}
	}
	if s.Quake == nil {
		s.Quake = map[string]QuakePackage{}
	}
	return s, nil
}

func (s *State) Save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.path, data, 0o644)
}
