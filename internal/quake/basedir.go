package quake

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/fetch"
	"doom-bridge/internal/fsutil"
)

// findCI returns the entry of dir whose name matches name ignoring case, or "". Original Steam
// and CD installs use names such as Id1/PAK0.PAK.
func findCI(dir, name string) string {
	if p := filepath.Join(dir, name); fsutil.Exists(p) {
		return p
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// IsBaseDir reports whether dir holds a Quake install: an id1 folder with pak0.pak.
func IsBaseDir(dir string) bool {
	id1 := findCI(dir, "id1")
	return id1 != "" && isDir(id1) && findCI(id1, "pak0.pak") != ""
}

// baseDirCandidates are the folders a Quake install is usually in, below home.
func baseDirCandidates(home string) []string {
	c := []string{
		".ironwail", ".quakespasm", ".vkquake", ".local/share/vkQuake", ".local/share/ironwail",
		"quake", "Quake", "Games/quake", "Games/Quake", "Games/gog/quake", "Games/gog/Quake",
		"Games/Heroic/Quake", "GOG Games/Quake", "Documents/games/quake",
		".local/share/Steam/steamapps/common/Quake", ".local/share/Steam/steamapps/common/Quake/rerelease",
		".steam/steam/steamapps/common/Quake", ".steam/steam/steamapps/common/Quake/rerelease",
	}
	var out []string
	for _, p := range c {
		out = append(out, filepath.Join(home, p))
	}
	// Flatpak ports keep their data in their sandbox's home.
	for _, d := range FlatpakDataDirs(home) {
		for _, sub := range []string{"", "data", "data/ironwail", "data/vkQuake", ".ironwail", ".quakespasm", ".vkquake"} {
			out = append(out, filepath.Join(d, sub))
		}
	}
	return out
}

// sdCardCandidates are Steam libraries on removable media (the Deck's SD card).
func sdCardCandidates() []string {
	var out []string
	for _, pat := range []string{"/run/media/*/steamapps/common/Quake", "/run/media/*/*/steamapps/common/Quake"} {
		m, _ := filepath.Glob(pat)
		for _, p := range m {
			out = append(out, p, filepath.Join(p, "rerelease"))
		}
	}
	return out
}

// FindBaseDirs lists the Quake base folders found below home and on SD cards, best guesses first,
// without duplicates.
func FindBaseDirs(home string) []string {
	cands := append(baseDirCandidates(home), sdCardCandidates()...)
	// Also any folder a little below ~/Games that holds an id1 folder.
	for _, root := range []string{filepath.Join(home, "Games"), filepath.Join(home, "GOG Games")} {
		fsutil.Walk(root, 4, func(p string) {
			if strings.EqualFold(filepath.Base(p), "pak0.pak") && strings.EqualFold(filepath.Base(filepath.Dir(p)), "id1") {
				cands = append(cands, filepath.Dir(filepath.Dir(p)))
			}
		})
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range cands {
		if !IsBaseDir(c) {
			continue
		}
		key := c
		if r, err := filepath.EvalSymlinks(c); err == nil {
			key = r
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

// BaseGame says which base game a mod runs on.
type BaseGame struct {
	ID     string // server slug: quake, hipnotic, rogue
	Folder string // its folder below the base folder, e.g. id1
}

// Flag is the command-line switch that loads a mission pack, or "".
func (b BaseGame) Flag() string {
	switch strings.ToLower(b.ID) {
	case "hipnotic":
		return "-hipnotic"
	case "rogue":
		return "-rogue"
	}
	return ""
}

// slugFolder is the usual folder of a base game slug.
func slugFolder(id string) string {
	switch strings.ToLower(id) {
	case "", "quake", "id1":
		return "id1"
	}
	return strings.ToLower(id)
}

// BaseGames finds base games in one Quake base folder by the SHA-256 of their pak0.pak; it hashes
// each folder's pak0.pak once.
type BaseGames struct {
	BaseDir string
	bySum   map[string]string // sha256 -> folder name
}

func (x *BaseGames) index() {
	if x.bySum != nil {
		return
	}
	x.bySum = map[string]string{}
	ents, _ := os.ReadDir(x.BaseDir)
	for _, e := range ents {
		if !e.IsDir() && e.Type()&os.ModeSymlink == 0 {
			continue
		}
		pak := findCI(filepath.Join(x.BaseDir, e.Name()), "pak0.pak")
		if pak == "" {
			continue
		}
		if sum, err := fetch.HashFile(pak); err == nil {
			if _, dup := x.bySum[sum]; !dup {
				x.bySum[sum] = e.Name()
			}
		}
	}
}

// Find locates base game id. With trusted hashes, a folder whose pak0.pak matches one of them is
// required; without, the slug's usual folder (quake: id1) just has to hold a pak0.pak.
func (x *BaseGames) Find(id, title string, trusted []string) (BaseGame, error) {
	name := title
	if name == "" {
		name = id
	}
	if len(trusted) > 0 {
		x.index()
		for _, t := range trusted {
			if f, ok := x.bySum[strings.ToLower(strings.TrimSpace(t))]; ok {
				return BaseGame{ID: id, Folder: f}, nil
			}
		}
		return BaseGame{}, fmt.Errorf("needs %s, but no pak0.pak in %s matches it (it is never downloaded; copy the game there)", name, x.BaseDir)
	}
	dir := findCI(x.BaseDir, slugFolder(id))
	if dir == "" || findCI(dir, "pak0.pak") == "" {
		return BaseGame{}, fmt.Errorf("needs %s, but %s has no pak0.pak", name, filepath.Join(x.BaseDir, slugFolder(id)))
	}
	return BaseGame{ID: id, Folder: filepath.Base(dir)}, nil
}
