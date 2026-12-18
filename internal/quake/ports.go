// Package quake finds Quake source ports and Quake base folders on this device, finds the base
// game a mod needs, and builds the command line that starts a mod.
package quake

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/runner"
)

// knownPort describes a Quake source port the bridge can find by itself. Flatpak IDs marked
// "guess" in the table were not checked against Flathub.
type knownPort struct {
	Name    string
	File    *regexp.Regexp // matches an executable's lower-cased file name
	Flatpak string         // Flatpak application ID, "" if none is known
}

func qport(name, filePattern, flatpak string) knownPort {
	return knownPort{name, regexp.MustCompile(`^(` + filePattern + `)([-_.]?v?[0-9][-_.0-9a-z]*)?([-_.](linux64|linux|x86_64|amd64|x64|64))*(\.appimage|\.x86_64)?$`), flatpak}
}

// KnownPorts lists the ports in order of preference: Ironwail first.
var knownPorts = []knownPort{
	qport("Ironwail", `ironwail`, "io.github.andrei_drexler.ironwail"),
	qport("Quakespasm-Spiked", `quakespasm-spiked|quakespasm_spiked|qss`, ""),
	qport("Quakespasm", `quakespasm`, "io.sourceforge.quakespasm.QuakeSpasm"), // Flatpak ID: guess
	qport("vkQuake", `vkquake`, "io.github.Novum.vkQuake"),
	qport("FTEQW", `fteqw|fteqw64|fteqw-sdl2|fteqw-gl|fteqw-glsdl2`, "info.triptohell.fteqw"), // Flatpak ID: guess
	qport("DarkPlaces", `darkplaces|darkplaces-sdl|darkplaces-glx`, ""),
}

// Port is a Quake source port: a program, or a Flatpak run through the flatpak command.
type Port struct {
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`    // program; empty for a Flatpak
	Flatpak string `json:"flatpak,omitempty"` // Flatpak application ID
}

// Label is how the port is shown.
func (p Port) Label() string {
	switch {
	case p.Flatpak != "":
		return p.Name + " (Flatpak)"
	case strings.HasSuffix(strings.ToLower(p.Path), ".appimage"):
		return p.Name + " (AppImage)"
	}
	return p.Name
}

// FlatpakRoots are the system and user Flatpak installations.
func FlatpakRoots(home string) []string {
	return []string{"/var/lib/flatpak/app", filepath.Join(home, ".local/share/flatpak/app")}
}

var homeRoots = []string{"Apps", "Applications", "Games", "Documents/games", "Downloads", ".local/bin"}

const maxDepth = 3

// ScanPorts looks for Quake ports: programs and AppImages below home's usual folders and in the
// PATH directories, and Flatpaks in flatpakRoots. The first match of each kind wins.
func ScanPorts(home string, pathDirs, flatpakRoots []string) []Port {
	found := map[string]Port{}
	consider := func(p string) {
		base := strings.ToLower(filepath.Base(p))
		for _, kp := range knownPorts {
			if _, dup := found[kp.Name]; dup || !kp.File.MatchString(base) {
				continue
			}
			if !programExtOK(base) || runner.ProgramProblem(p) != "" {
				continue
			}
			found[kp.Name] = Port{Name: kp.Name, Path: p}
			return
		}
	}
	for _, r := range homeRoots {
		fsutil.Walk(filepath.Join(home, r), maxDepth, consider)
	}
	for _, d := range pathDirs {
		if d != "" {
			fsutil.Walk(d, 1, consider)
		}
	}
	var out []Port
	for _, kp := range knownPorts {
		if p, ok := found[kp.Name]; ok {
			out = append(out, p)
		}
	}
	for _, kp := range knownPorts {
		if kp.Flatpak == "" {
			continue
		}
		for _, r := range flatpakRoots {
			if fsutil.Exists(filepath.Join(r, kp.Flatpak, "current", "active")) {
				out = append(out, Port{Name: kp.Name, Flatpak: kp.Flatpak})
				break
			}
		}
	}
	return out
}

// PortFromPath makes a port of a program chosen by hand, named after the known port it looks like.
func PortFromPath(p string) Port {
	base := strings.ToLower(filepath.Base(p))
	for _, kp := range knownPorts {
		if kp.File.MatchString(base) {
			return Port{Name: kp.Name, Path: p}
		}
	}
	name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	return Port{Name: name, Path: p}
}

// Problem says why the port cannot be started, or "".
func (p Port) Problem() string {
	if p.Flatpak != "" {
		return ""
	}
	return runner.ProgramProblem(p.Path)
}

// ProcessName is the name the port's process runs under, for "is it running" checks, or "".
func (p Port) ProcessName() string {
	n := ""
	switch {
	case p.Path != "":
		n = strings.ToLower(filepath.Base(p.Path))
	case p.Flatpak != "":
		for _, kp := range knownPorts {
			if kp.Flatpak == p.Flatpak {
				n = strings.ToLower(kp.Name)
			}
		}
	}
	if len(n) > 15 {
		n = n[:15]
	}
	return n
}

// FlatpakDataDirs lists the per-app folders of the known Flatpaks below home.
func FlatpakDataDirs(home string) []string {
	var out []string
	for _, kp := range knownPorts {
		if kp.Flatpak != "" {
			out = append(out, filepath.Join(home, ".var", "app", kp.Flatpak))
		}
	}
	return out
}

// programExtOK rejects data files that share a port's name (ironwail.cfg, quakespasm.pak) on file
// systems that mark everything executable.
func programExtOK(base string) bool {
	ext := filepath.Ext(base)
	switch ext {
	case "", ".appimage", ".x86_64", ".bin", ".sh":
		return true
	}
	_, err := strconv.Atoi(strings.TrimPrefix(ext, ".")) // a version, as in ironwail-0.8.0
	return err == nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
