package couchdoom

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/fsutil"
)

// ErrNoSettings means couch-doom has not created its settings.ini yet (it has never run).
var ErrNoSettings = errors.New("couch-doom has no settings.ini yet; start it once, then try again")

const launcherSource = "doomrunner"

// RegisterLaunchers makes couch-doom's "Choose launcher" list show the given options.json files.
//
// couch-doom looks in a few fixed places on its own; any other file has to be in the
// [added_launchers] list of its state/settings.ini, the same list a browsed-to launcher goes into.
// Entries below ownedDir are replaced by paths; every other line of the file is kept as it is.
func RegisterLaunchers(stateDir, ownedDir string, paths []string) error {
	file := filepath.Join(stateDir, "settings.ini")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoSettings
	}
	if err != nil {
		return err
	}
	out := rewriteAddedLaunchers(string(data), ownedDir, paths)
	if out == string(data) {
		return nil
	}
	if err := fsutil.WriteFileAtomic(file+".bridge-bak", data, 0o644); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(file, []byte(out), 0o644)
}

func indented(l string) bool { return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") }

func rewriteAddedLaunchers(text, ownedDir string, paths []string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	owned := filepath.Clean(ownedDir) + string(filepath.Separator)
	isOwned := func(entry string) bool {
		_, p, ok := strings.Cut(entry, "|")
		return ok && strings.HasPrefix(filepath.Clean(strings.TrimSpace(p))+string(filepath.Separator), owned)
	}

	head := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "[added_launchers]" && !indented(l) {
			head = i
			break
		}
	}
	var kept []string
	before, after := lines, []string(nil)
	if head >= 0 {
		end := len(lines)
		for j := head + 1; j < len(lines); j++ {
			if t := strings.TrimSpace(lines[j]); strings.HasPrefix(t, "[") && !indented(lines[j]) {
				end = j
				break
			}
		}
		key := -1
		for j := head + 1; j < end; j++ {
			t := strings.TrimSpace(lines[j])
			if !indented(lines[j]) && strings.HasPrefix(t, "items") && strings.Contains(t, "=") {
				key = j
				break
			}
		}
		if key < 0 {
			before, after = lines[:head+1], lines[head+1:]
		} else {
			_, first, _ := strings.Cut(lines[key], "=")
			if f := strings.TrimSpace(first); f != "" {
				kept = append(kept, f)
			}
			j := key + 1
			for ; j < end; j++ {
				if t := strings.TrimSpace(lines[j]); t != "" {
					if !indented(lines[j]) {
						break
					}
					kept = append(kept, t)
				}
			}
			before, after = lines[:key], lines[j:]
		}
	} else {
		before = append(append([]string{}, lines...), "")
		for len(before) > 1 && before[len(before)-1] == "" && before[len(before)-2] == "" {
			before = before[:len(before)-1]
		}
		before = append(before, "[added_launchers]", "; Launchers you dropped onto the window. One source|path per line.")
	}

	var entries []string
	for _, e := range kept {
		if !isOwned(e) {
			entries = append(entries, e)
		}
	}
	for _, p := range paths {
		entries = append(entries, launcherSource+"|"+p)
	}
	res := append([]string{}, before...)
	if len(entries) == 0 {
		res = append(res, "items =")
	} else {
		res = append(res, "items =")
		for _, e := range entries {
			res = append(res, "    "+e)
		}
	}
	if len(after) == 0 || after[0] != "" {
		res = append(res, "")
	}
	res = append(res, after...)
	return strings.Join(res, "\n")
}
