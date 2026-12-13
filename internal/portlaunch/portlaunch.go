// Package portlaunch gives couch-doom one launcher entry per source port.
//
// For every engine in DoomRunnerPlus it writes <library>/launchers/<engine>.json, a copy
// of the main options.json whose doom-bridge presets launch with that engine, and lists the
// copies in couch-doom's "Choose launcher" menu. Picking an entry there picks the source port.
package portlaunch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/couchdoom"
	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/runner"
)

// Result says what Update did.
type Result struct {
	Written []string // engine names that got a launcher file
	Skipped []string // engines left out, each with the reason ("uzdooom: not found at …")
	Removed []string // stale launcher files deleted
	Note    string   // a problem that did not stop the files being written
}

// Update (re)writes the launcher copies of doc and registers them with couch-doom.
// ownedTitles are the separator titles whose presets the copies switch to each engine.
func Update(doc *runner.Doc, libraryDir, stateDir string, ownedTitles []string) (Result, error) {
	var res Result
	if !doc.UsesAbsolutePaths() {
		return res, errors.New("DoomRunnerPlus is set to store relative paths, so a copy of options.json in another folder would break; enable absolute paths there first")
	}
	root := filepath.Join(libraryDir, "launchers")
	var paths []string
	want := map[string]bool{}
	for _, e := range doc.Engines() {
		if why := unavailable(e.Path); why != "" {
			res.Skipped = append(res.Skipped, e.Name+": "+why) // e.g. a leftover entry for a removed port
			continue
		}
		// couch-doom labels every such entry "DoomRunner" and shows the file's path underneath,
		// so the file is named after the port to make it readable there.
		name := fsutil.SafeName(e.Name) + ".json"
		if want[strings.ToLower(name)] {
			continue
		}
		want[strings.ToLower(name)] = true
		file := filepath.Join(root, name)
		if err := doc.WithEngine(e.ID, ownedTitles).WriteCopy(file); err != nil {
			return res, err
		}
		paths = append(paths, file)
		res.Written = append(res.Written, e.Name)
	}
	entries, _ := os.ReadDir(root)
	for _, en := range entries {
		switch {
		case en.IsDir() && fsutil.Exists(filepath.Join(root, en.Name(), "options.json")):
			// Layout used before the files were named after their port.
			if os.RemoveAll(filepath.Join(root, en.Name())) == nil {
				res.Removed = append(res.Removed, en.Name())
			}
		case !en.IsDir() && strings.EqualFold(filepath.Ext(en.Name()), ".json") && !want[strings.ToLower(en.Name())]:
			if os.Remove(filepath.Join(root, en.Name())) == nil {
				res.Removed = append(res.Removed, en.Name())
			}
		}
	}

	switch {
	case stateDir == "":
		res.Note = "couch-doom state folder is not set; launcher files were written but not listed in couch-doom"
	case runner.ProcessRunning("couchdoom"):
		res.Note = "couch-doom is running; close it and update again to list the launchers there"
	default:
		if err := couchdoom.RegisterLaunchers(stateDir, root, paths); err != nil {
			res.Note = fmt.Sprintf("launcher files were written but not listed in couch-doom: %v", err)
		}
	}
	return res, nil
}

// unavailable says why the program at path cannot be started as a source port, or "" if it can.
func unavailable(path string) string {
	if path == "" {
		return "no program set"
	}
	info, err := os.Stat(path) // follows symlinks, so a dangling link is "not found"
	switch {
	case err != nil:
		return "not found at " + path
	case info.IsDir():
		return path + " is a folder, not a program"
	case !info.Mode().IsRegular():
		return path + " is not a program"
	case info.Mode().Perm()&0o111 == 0:
		return path + " is not executable"
	}
	return ""
}
