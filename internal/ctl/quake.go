package ctl

import (
	"errors"
	"fmt"
	"os"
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
	p := cfg.QuakePort()
	if p == nil {
		return nil, quake.Launch{}, errors.New("no Quake source port found; add one in Settings (Quake mode)")
	}
	return p, quake.Launch{BaseDir: m.BaseDir, Gamedir: m.Gamedir, BaseGame: m.BaseGame, StartMap: m.StartMap, Extra: cfg.Quake.Args}, nil
}

// PlayQuake starts the chosen port on an installed mod and returns without waiting for it.
func (c *Controller) PlayQuake(m QuakeMod) error {
	port, l, err := QuakeLaunch(c.Config(), m)
	if err != nil {
		return err
	}
	cmd, err := l.Command(*port)
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", port.Name, err)
	}
	go cmd.Wait()
	return nil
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
