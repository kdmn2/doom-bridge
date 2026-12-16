package couchdoom

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"doom-bridge/internal/fsutil"
)

var exeName = regexp.MustCompile(`^(couchdoom|couch-doom)$`)

var searchRoots = []string{"Apps", "Applications", "Games", "Documents", "Downloads", ".local/bin", "Desktop"}

// Locate finds a couch-doom program below home (a few folders deep) or in the PATH directories,
// and the state folder it reads descriptions.json from.
//
// A downloaded build keeps its state in a "state" folder beside its executable; only pip/AUR
// installs use ~/.local/share/couch-doom/state. exe is "" when none was found, and state is ""
// when neither location can be determined.
func Locate(home string, pathDirs []string) (exe, state string) {
	consider := func(p string) {
		if exe != "" || !exeName.MatchString(strings.ToLower(filepath.Base(p))) {
			return
		}
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			exe = p
		}
	}
	for _, r := range searchRoots {
		fsutil.Walk(filepath.Join(home, r), 3, consider)
	}
	for _, d := range pathDirs {
		if d != "" && exe == "" {
			fsutil.Walk(d, 1, consider)
		}
	}
	if exe != "" {
		return exe, filepath.Join(filepath.Dir(exe), "state")
	}
	if p := filepath.Join(home, ".local/share/couch-doom/state"); fsutil.Exists(p) {
		return "", p
	}
	return "", ""
}

var nearName = regexp.MustCompile(`(?i)^(couchdoom|couch-doom)([._-].*)?$`)

// LocateNear finds the couch-doom program that belongs to a configured state folder. A downloaded
// build keeps "state" beside its executable, so the program is looked for in the state folder's
// parent. It returns ""
// when nothing executable is there.
func LocateNear(stateDir string) string {
	if stateDir == "" {
		return ""
	}
	dir := filepath.Dir(filepath.Clean(stateDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() || !nearName.MatchString(e.Name()) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return p
		}
	}
	return ""
}
