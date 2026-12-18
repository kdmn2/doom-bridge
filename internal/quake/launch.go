package quake

import (
	"errors"
	"os/exec"
	"strings"
)

// Launch is what starting one installed mod needs.
type Launch struct {
	BaseDir  string
	Gamedir  string
	BaseGame string // base game slug: quake, hipnotic, rogue
	StartMap string
	Extra    string // extra arguments, split on spaces
}

// Args builds the port's command line: -basedir, -game, the mission pack switch, the extra
// arguments, then +map. Without a gamedir the port starts plain Quake.
func (l Launch) Args() []string {
	args := []string{"-basedir", l.BaseDir}
	if l.Gamedir != "" {
		args = append(args, "-game", l.Gamedir)
		if f := (BaseGame{ID: l.BaseGame}).Flag(); f != "" {
			args = append(args, f)
		}
	}
	args = append(args, strings.Fields(l.Extra)...)
	if m := strings.TrimSpace(l.StartMap); m != "" && l.Gamedir != "" {
		args = append(args, "+map", m)
	}
	return args
}

// Command returns the command that starts the mod with port. A Flatpak is given access to the
// base folder, which is usually outside its sandbox.
func (l Launch) Command(p Port) (*exec.Cmd, error) {
	if l.BaseDir == "" {
		return nil, errors.New("no Quake base folder set")
	}
	if p.Flatpak != "" {
		args := append([]string{"run", "--filesystem=" + l.BaseDir, p.Flatpak}, l.Args()...)
		return exec.Command("flatpak", args...), nil
	}
	if prob := p.Problem(); prob != "" {
		return nil, errors.New(p.Name + ": " + prob)
	}
	cmd := exec.Command(p.Path, l.Args()...)
	cmd.Dir = l.BaseDir
	return cmd, nil
}
