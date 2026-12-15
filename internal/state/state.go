// Package state remembers what doom-bridge installed so it can update and clean up.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"doom-bridge/internal/fsutil"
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

type State struct {
	Saves    map[string]SaveBase `json:"saves,omitempty"` // by "scope|path"
	Selected []string            `json:"selected_collections"`
	Groups   []string            `json:"groups,omitempty"` // separator titles doom-bridge owns in options.json
	Packages map[string]Package  `json:"packages"`         // by packageId
	path     string
}

func Load(dir string) (*State, error) {
	s := &State{Packages: map[string]Package{}, path: filepath.Join(dir, "state.json")}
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
	return s, nil
}

func (s *State) Save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.path, data, 0o644)
}
