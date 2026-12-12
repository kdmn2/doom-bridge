// Package runner edits DoomRunnerPlus's options.json, the file couch-doom reads presets from.
//
// The file is handled as generic JSON so keys this program does not know about
// survive unchanged. Only one block of presets, introduced by a separator with a
// fixed title, is ever replaced.
package runner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"doom-bridge/internal/fsutil"
)

type Doc struct {
	Path string
	root map[string]any
}

type Engine struct{ ID, Name, Path string }
type IWAD struct{ Name, Path string }

func Load(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep numbers byte-exact
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if root == nil {
		return nil, fmt.Errorf("%s: not a JSON object", path)
	}
	return &Doc{Path: path, root: root}, nil
}

func obj(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// Engines lists configured engines in file order.
func (d *Doc) Engines() []Engine {
	var out []Engine
	list, _ := obj(d.root, "engines")["engine_list"].([]any)
	for _, it := range list {
		m, _ := it.(map[string]any)
		if m == nil || m["separator"] == true || str(m, "id") == "" {
			continue
		}
		out = append(out, Engine{ID: str(m, "id"), Name: str(m, "name"), Path: str(m, "path")})
	}
	return out
}

// DefaultEngineID is the configured default engine, else the first one.
func (d *Doc) DefaultEngineID() string {
	engines := d.Engines()
	want := str(obj(d.root, "engines"), "default_engine")
	for _, e := range engines {
		if e.ID == want || e.Name == want {
			return e.ID
		}
	}
	if len(engines) > 0 {
		return engines[0].ID
	}
	return ""
}

// IWADs returns the IWADs DoomRunnerPlus knows: its explicit list, or the files in its IWAD folder.
func (d *Doc) IWADs() []IWAD {
	sec := obj(d.root, "IWADs")
	var out []IWAD
	if auto, _ := sec["auto_update"].(bool); auto {
		dir := str(sec, "directory")
		if dir == "" {
			return nil
		}
		sub, _ := sec["search_subdirs"].(bool)
		filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if p != dir && !sub {
					return filepath.SkipDir
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".wad", ".iwad", ".pk3", ".ipk3", ".pk7", ".ipk7":
				out = append(out, IWAD{Name: e.Name(), Path: p})
			}
			return nil
		})
		return out
	}
	list, _ := sec["IWAD_list"].([]any)
	for _, it := range list {
		m, _ := it.(map[string]any)
		if m == nil || m["separator"] == true || str(m, "path") == "" {
			continue
		}
		out = append(out, IWAD{Name: str(m, "name"), Path: str(m, "path")})
	}
	return out
}

// DefaultIWAD returns the path of DoomRunnerPlus's default IWAD, if one is set and known.
func (d *Doc) DefaultIWAD() string {
	want := str(obj(d.root, "IWADs"), "default_iwad")
	if want == "" {
		return ""
	}
	for _, w := range d.IWADs() {
		if w.Path == want || w.Name == want {
			return w.Path
		}
	}
	return ""
}

// NewPreset builds a preset with every key DoomRunnerPlus's loader reads.
// mods are loaded in the given order, which is the server's authoritative load order.
func NewPreset(name, engineID, iwadPath string, mods []string) map[string]any {
	list := make([]any, 0, len(mods))
	for _, m := range mods {
		list = append(list, map[string]any{"path": m, "checked": true})
	}
	return map[string]any{
		"name":                 name,
		"selected_engine":      engineID,
		"selected_config":      "",
		"selected_IWAD":        iwadPath,
		"selected_mappacks":    []any{},
		"mods":                 list,
		"load_maps_after_mods": false,
		"use_gamescope":        false,
		"gamescope_args":       "",
		"alternative_paths":    map[string]any{},
		"additional_args":      "",
		"env_vars":             map[string]any{},
	}
}

func isSeparator(p any) bool {
	m, _ := p.(map[string]any)
	return m != nil && m["separator"] == true
}

func sepTitle(p any) string {
	m, _ := p.(map[string]any)
	return strings.Trim(strings.TrimSpace(str(m, "name")), "-– ")
}

// ReplaceBlock replaces the presets under the separator titled section with the given
// presets, creating the separator at the end if it is absent. Presets outside the block
// are not touched. The block ends at the next separator.
func (d *Doc) ReplaceBlock(section string, presets []map[string]any) {
	old, _ := d.root["presets"].([]any)
	var out []any
	inBlock, found := false, false
	for _, p := range old {
		if isSeparator(p) {
			if sepTitle(p) == section {
				inBlock, found = true, true
				out = append(out, p)
				for _, np := range presets {
					out = append(out, np)
				}
				continue
			}
			inBlock = false
		}
		if inBlock {
			continue
		}
		out = append(out, p)
	}
	if !found {
		out = append(out, map[string]any{"name": "--- " + section + " ---", "separator": true})
		for _, np := range presets {
			out = append(out, np)
		}
	}
	d.root["presets"] = out
}

// BlockNames returns the names of the presets currently in the block.
func (d *Doc) BlockNames(section string) []string {
	old, _ := d.root["presets"].([]any)
	var names []string
	in := false
	for _, p := range old {
		if isSeparator(p) {
			in = sepTitle(p) == section
			continue
		}
		if in {
			m, _ := p.(map[string]any)
			names = append(names, str(m, "name"))
		}
	}
	return names
}

// Save backs up the current file next to it, then writes the new content atomically.
// Only the three newest backups are kept.
func (d *Doc) Save() error {
	cur, err := os.ReadFile(d.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if cur != nil {
		bak := d.Path + ".bridge-" + time.Now().Format("20060102-150405") + ".bak"
		if err := fsutil.WriteFileAtomic(bak, cur, 0o644); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		pruneBackups(d.Path, 3)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "\t")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d.root); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(d.Path, buf.Bytes(), 0o644)
}

func pruneBackups(path string, keep int) {
	matches, _ := filepath.Glob(path + ".bridge-*.bak")
	// names embed a sortable timestamp, so lexical order is chronological
	for len(matches) > keep {
		os.Remove(matches[0])
		matches = matches[1:]
	}
}
