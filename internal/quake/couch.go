package quake

import (
	"path/filepath"
	"regexp"
	"strings"

	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/runner"
)

// couchQuakeName matches couch-quake's program: the pip script (couch-quake), the PyInstaller
// build (CouchQuake) and AppImages or versioned builds of either.
var couchQuakeName = regexp.MustCompile(`^(couch-?quake)([-_.]v?[0-9][-_.0-9a-z]*)?([-_.](linux|x86_64|amd64))*(\.appimage|\.x86_64)?$`)

var couchRoots = []string{"Apps", "Applications", "Games", "Documents", "Downloads", ".local/bin", "Desktop"}

// LocateCouchQuake finds a couch-quake program below home (a few folders deep) or in the PATH
// directories, in the same places couch-doom is looked for. It returns "" when there is none.
func LocateCouchQuake(home string, pathDirs []string) string {
	exe := ""
	consider := func(p string) {
		base := strings.ToLower(filepath.Base(p))
		if exe != "" || !couchQuakeName.MatchString(base) || !programExtOK(base) || runner.ProgramProblem(p) != "" {
			return
		}
		exe = p
	}
	for _, r := range couchRoots {
		fsutil.Walk(filepath.Join(home, r), 3, consider)
	}
	for _, d := range pathDirs {
		if d != "" && exe == "" {
			fsutil.Walk(d, 1, consider)
		}
	}
	return exe
}

// IronwailFlatpak is Ironwail's Flatpak application ID.
const IronwailFlatpak = "io.github.andrei_drexler.ironwail"

// IronwailUserDirs are the folders where Ironwail may keep a gamedir's saves and config.cfg
// instead of the gamedir itself: ~/.ironwail/<gamedir>, and the Flatpak's copy of that folder
// (~/.var/app/<id>/.ironwail/<gamedir>, a guess at where the sandbox keeps ~/.ironwail).
func IronwailUserDirs(home, gamedir string) []string {
	return []string{
		filepath.Join(home, ".ironwail", gamedir),
		filepath.Join(home, ".var", "app", IronwailFlatpak, ".ironwail", gamedir),
		filepath.Join(home, ".var", "app", IronwailFlatpak, "data", "ironwail", gamedir),
	}
}

// IsIronwail reports whether p is Ironwail.
func (p Port) IsIronwail() bool {
	return p.Flatpak == IronwailFlatpak || strings.EqualFold(p.Name, "Ironwail")
}

// Matches reports whether id names this port: its label, name, Flatpak ID, program path or
// program file name, ignoring case.
func (p Port) Matches(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	for _, s := range []string{p.Label(), p.Name, p.Flatpak, p.Path, filepath.Base(p.Path)} {
		if s != "" && s != "." && strings.EqualFold(s, id) {
			return true
		}
	}
	return false
}
