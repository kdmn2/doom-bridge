package runner

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// knownPort describes a source port doom-bridge can register in DoomRunnerPlus by itself.
// Entries marked unverified are best guesses for the family name and config folder.
type knownPort struct {
	Name   string         // engine name shown in DoomRunnerPlus
	Family string         // DoomRunnerPlus family
	File   *regexp.Regexp // matches an executable's lower-cased file name
	Dir    string         // config and data directory, relative to $HOME
}

func port(name, family, filePattern, dir string) knownPort {
	return knownPort{name, family, regexp.MustCompile(`^(` + filePattern + `)([-_.]?v?[0-9][-_.0-9a-z]*)?(\.appimage)?$`), dir}
}

var knownPorts = []knownPort{
	port("uzdoom", "ZDoom", `uzdoom`, ".config/uzdoom"),
	port("gzdoom", "ZDoom", `gzdoom`, ".config/gzdoom"),
	port("lzdoom", "ZDoom", `lzdoom`, ".config/lzdoom"),
	port("dsda-doom", "PrBoom", `dsda-doom`, ".dsda-doom"),
	port("nyan-doom", "PrBoom", `nyan-doom`, ".nyan-doom"),
	port("prboom-plus", "PrBoom", `prboom-plus`, ".prboom-plus"),
	port("woof-doom", "MBF", `woof|woof-doom`, ".local/share/woof-doom"),
	port("nugget-doom", "MBF", `nugget-doom`, ".local/share/nugget-doom"),
	// DoomRunner has no Helion family (its families: ZDoom, ChocolateDoom, PrBoom, MBF, EDGE, KEX),
	// and an unknown one makes couch-doom use Chocolate Doom's "-merge". PrBoom passes "-file".
	// The config folder is an unverified guess.
	port("helion", "PrBoom", `helion`, ".config/helion"),
}

// FoundPort is a source port executable found on disk.
type FoundPort struct{ Name, Family, Path, ConfigDir string }

// scan roots under $HOME (searched a few levels deep) and plain PATH directories.
var homeRoots = []string{"Apps", "Applications", "Games", "Documents/games", "Downloads", ".local/bin", ".local/share/applications"}

const maxDepth = 3

// ScanPorts looks for known source port executables below home and in the PATH directories.
// For each port the first match wins; home locations are tried before PATH.
func ScanPorts(home string, pathDirs []string) []FoundPort {
	found := map[string]FoundPort{}
	consider := func(path string) {
		base := strings.ToLower(filepath.Base(path))
		for _, kp := range knownPorts {
			if _, dup := found[kp.Name]; dup || !kp.File.MatchString(base) {
				continue
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
				continue
			}
			dir := filepath.Join(home, kp.Dir)
			found[kp.Name] = FoundPort{Name: kp.Name, Family: kp.Family, Path: path, ConfigDir: dir}
		}
	}
	walk := func(root string, depth int) {
		rootDepth := strings.Count(filepath.Clean(root), string(filepath.Separator))
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.Count(p, string(filepath.Separator))-rootDepth >= depth {
					return fs.SkipDir
				}
				return nil
			}
			consider(p)
			return nil
		})
	}
	for _, r := range homeRoots {
		walk(filepath.Join(home, r), maxDepth)
	}
	for _, d := range pathDirs {
		if d != "" {
			walk(d, 1)
		}
	}
	out := make([]FoundPort, 0, len(found))
	for _, f := range found {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// AddEngines registers the found ports that DoomRunnerPlus does not know yet (matched by name or
// executable path) and returns the names added. The caller saves the document.
func (d *Doc) AddEngines(found []FoundPort) []string {
	eng := obj(d.root, "engines")
	if eng == nil {
		eng = map[string]any{}
		d.root["engines"] = eng
	}
	list, _ := eng["engine_list"].([]any)
	have := map[string]bool{}
	ids := map[string]bool{}
	for _, e := range d.Engines() {
		have[strings.ToLower(e.Name)] = true
		have[realPath(e.Path)] = true
		ids[e.ID] = true
	}
	var added []string
	for _, f := range found {
		if have[strings.ToLower(f.Name)] || have[realPath(f.Path)] {
			continue
		}
		id := newID(ids)
		list = append(list, map[string]any{
			"config_dir": f.ConfigDir, "data_dir": f.ConfigDir,
			"family": f.Family, "id": id, "name": f.Name, "path": f.Path,
		})
		added = append(added, f.Name)
	}
	if len(added) > 0 {
		eng["engine_list"] = list
	}
	return added
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func newID(taken map[string]bool) string {
	for {
		b := make([]byte, 4)
		rand.Read(b)
		id := strings.ToUpper(fmt.Sprintf("%x", b))
		if !taken[id] {
			taken[id] = true
			return id
		}
	}
}

// RegisterPorts scans this machine for source ports and adds the missing ones to the
// DoomRunnerPlus options file at path (backing it up first). It returns the names added.
func RegisterPorts(path string) ([]string, error) {
	if IsRunning() {
		return nil, errors.New("DoomRunner is running: close it first, it would overwrite the change on exit")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	doc, err := Load(path)
	if err != nil {
		return nil, err
	}
	added := doc.AddEngines(ScanPorts(home, filepath.SplitList(os.Getenv("PATH"))))
	if len(added) == 0 {
		return nil, nil
	}
	return added, doc.Save()
}
