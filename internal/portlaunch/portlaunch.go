// Package portlaunch gives couch-doom one launcher entry per source port.
//
// For every engine in DoomRunnerPlus it writes <library>/launchers/<engine>/options.json, a copy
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
	Removed []string // stale launcher folders deleted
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
		if e.Path == "" || !fsutil.Exists(e.Path) {
			continue // a leftover entry for a port that is not installed
		}
		dir := fsutil.SafeName(strings.ToLower(e.Name))
		if want[dir] {
			continue
		}
		want[dir] = true
		file := filepath.Join(root, dir, "options.json")
		if err := doc.WithEngine(e.ID, ownedTitles).WriteCopy(file); err != nil {
			return res, err
		}
		paths = append(paths, file)
		res.Written = append(res.Written, e.Name)
	}
	entries, _ := os.ReadDir(root)
	for _, en := range entries {
		if en.IsDir() && !want[en.Name()] && fsutil.Exists(filepath.Join(root, en.Name(), "options.json")) {
			if os.RemoveAll(filepath.Join(root, en.Name())) == nil {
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
