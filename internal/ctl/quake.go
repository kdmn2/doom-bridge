package ctl

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"doom-bridge/internal/config"
	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/quake"
	"doom-bridge/internal/state"
)

// QuakeMod is one installed Quake package, as Play lists it.
type QuakeMod struct {
	PackageID string
	state.QuakePackage
}

// QuakeMods lists the Quake packages installed in the current base folder, by title.
func (c *Controller) QuakeMods() []QuakeMod {
	st, err := state.Load(config.DataDir())
	if err != nil {
		return nil
	}
	return quakeMods(st, c.Config().Quake.BaseDir)
}

func quakeMods(st *state.State, basedir string) []QuakeMod {
	var out []QuakeMod
	for id, p := range st.Quake {
		if p.BaseDir == basedir && fsutil.Exists(filepath.Join(p.BaseDir, p.Gamedir)) && len(p.Files) > 0 {
			out = append(out, QuakeMod{id, p})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out
}

// FindQuakeMod picks an installed mod by package id, gamedir or title (ignoring case).
func FindQuakeMod(st *state.State, basedir, name string) (QuakeMod, error) {
	mods := quakeMods(st, basedir)
	if name == "" {
		if len(mods) == 1 {
			return mods[0], nil
		}
		return QuakeMod{}, fmt.Errorf("%d Quake mods are installed; name one (package id or gamedir)", len(mods))
	}
	for _, m := range mods {
		if m.PackageID == name || strings.EqualFold(m.Gamedir, name) || strings.EqualFold(m.Title, name) {
			return m, nil
		}
	}
	return QuakeMod{}, fmt.Errorf("no installed Quake mod named %q", name)
}

// QuakeLaunch is the launch of one mod with the configured port and arguments.
func QuakeLaunch(cfg config.Config, m QuakeMod) (*quake.Port, quake.Launch, error) {
	p, err := cfg.QuakePortByID("")
	if err != nil {
		return nil, quake.Launch{}, err
	}
	return p, quake.Launch{BaseDir: m.BaseDir, Gamedir: m.Gamedir, BaseGame: m.BaseGame, StartMap: m.StartMap, Extra: cfg.Quake.Args}, nil
}

// QuakePlayCommand builds what "play --game quake" runs, from the state alone (no server):
//   - with mod (package id, gamedir or title): the port (portID, or the default one) on that
//     mod: -basedir, -game, the mission pack switch, the extra arguments and +map;
//   - without mod and without portID: couch-quake when it is found below home or in pathDirs;
//   - otherwise: the port with -basedir only, i.e. plain Quake.
//
// It returns the command and a name for messages.
func QuakePlayCommand(cfg config.Config, st *state.State, mod, portID, home string, pathDirs []string) (*exec.Cmd, string, error) {
	l := quake.Launch{BaseDir: cfg.Quake.BaseDir, Extra: cfg.Quake.Args}
	if mod != "" {
		m, err := FindQuakeMod(st, cfg.Quake.BaseDir, mod)
		if err != nil {
			return nil, "", err
		}
		l = quake.Launch{BaseDir: m.BaseDir, Gamedir: m.Gamedir, BaseGame: m.BaseGame, StartMap: m.StartMap, Extra: cfg.Quake.Args}
	} else if portID == "" {
		if exe := quake.LocateCouchQuake(home, pathDirs); exe != "" {
			cmd := exec.Command(exe)
			cmd.Dir = filepath.Dir(exe)
			return cmd, "couch-quake", nil
		}
	}
	if l.BaseDir == "" {
		return nil, "", errors.New("the Quake base folder is not set (Settings, in Quake mode)")
	}
	p, err := cfg.QuakePortByID(portID)
	if err != nil {
		return nil, "", err
	}
	cmd, err := l.Command(*p)
	if err != nil {
		return nil, "", err
	}
	return cmd, p.Name, nil
}

// RunBetweenSaves runs syncSaves, then cmd (waiting for it to exit), then syncSaves again. A
// failed saves sync never keeps the player from playing; the result is then 1, as it is when the
// game fails.
func RunBetweenSaves(name string, cmd *exec.Cmd, syncSaves func() int, stderr io.Writer) int {
	before := syncSaves()
	runErr := cmd.Run()
	if runErr != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, runErr)
	}
	after := syncSaves()
	if runErr != nil || before != 0 || after != 0 {
		return 1
	}
	return 0
}

// CheckQuakePlay reports why "play --game quake" with mod ("" = couch-quake or plain Quake) could
// not start, without starting anything; label names what would start.
func (c *Controller) CheckQuakePlay(mod string) (label string, err error) {
	st, err := state.Load(config.DataDir())
	if err != nil {
		return "", err
	}
	_, label, err = QuakePlayCommand(c.Config(), st, mod, "", fsutil.Home(), filepath.SplitList(os.Getenv("PATH")))
	return label, err
}

// ScanQuakePorts looks for Quake ports on this device, adds the new ones and drops listed ones
// that are gone. It returns the labels of those added.
func (c *Controller) ScanQuakePorts() ([]string, error) {
	home := fsutil.Home()
	found := quake.ScanPorts(home, filepath.SplitList(os.Getenv("PATH")), quake.FlatpakRoots(home))
	cfg := c.Config()
	var kept []quake.Port
	for _, p := range cfg.Quake.Ports {
		if p.Problem() == "" && (p.Flatpak == "" || containsFlatpak(found, p.Flatpak)) {
			kept = append(kept, p)
		}
	}
	var added []string
	for _, f := range found {
		dup := false
		for _, k := range kept {
			dup = dup || (f.Flatpak != "" && f.Flatpak == k.Flatpak) || (f.Path != "" && f.Path == k.Path)
		}
		if !dup {
			kept = append(kept, f)
			added = append(added, f.Label())
		}
	}
	return added, c.Update(func(n *config.Config) { n.Quake.Ports = kept })
}

func containsFlatpak(ps []quake.Port, id string) bool {
	for _, p := range ps {
		if p.Flatpak == id {
			return true
		}
	}
	return false
}

// AddQuakePort adds a Quake port program by path.
func (c *Controller) AddQuakePort(path string) error {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") {
		path = filepath.Join(fsutil.Home(), path[2:])
	}
	p := quake.PortFromPath(path)
	if prob := p.Problem(); prob != "" {
		return errors.New(prob)
	}
	return c.Update(func(n *config.Config) {
		for _, k := range n.Quake.Ports {
			if k.Path == p.Path {
				return
			}
		}
		n.Quake.Ports = append(n.Quake.Ports, p)
	})
}

// QuakeBaseDirs lists the Quake base folders found on this device, the configured one first.
func (c *Controller) QuakeBaseDirs() []string {
	cur := c.Config().Quake.BaseDir
	out := []string{}
	if cur != "" {
		out = append(out, cur)
	}
	for _, d := range quake.FindBaseDirs(fsutil.Home()) {
		if d != cur {
			out = append(out, d)
		}
	}
	return out
}
