// Package couchdoom writes couch-doom's per-WAD description overrides.
package couchdoom

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/fsutil"
)

// Entry mirrors one value of couch-doom's state/descriptions.json.
type Entry struct {
	Title       string `json:"title,omitempty"`
	Author      string `json:"author,omitempty"`
	Year        string `json:"year,omitempty"`
	Description string `json:"description,omitempty"`
}

// Update merges set into <stateDir>/descriptions.json after removing the keys in remove.
// Keys are file names; every other key in the file is left as is.
func Update(stateDir string, remove []string, set map[string]Entry) error {
	path := filepath.Join(stateDir, "descriptions.json")
	all := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(data, &all); err != nil {
			return err // never overwrite a file we cannot read back
		}
	}
	drop := map[string]bool{}
	for _, k := range remove {
		drop[strings.ToLower(k)] = true
	}
	for k := range all {
		if drop[strings.ToLower(k)] {
			delete(all, k)
		}
	}
	for k, v := range set {
		for existing := range all {
			if strings.EqualFold(existing, k) {
				delete(all, existing)
			}
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		all[k] = raw
	}
	out, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, append(out, '\n'), 0o644)
}
