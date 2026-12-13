// Package standalone lets doom-bridge keep its own presets file, so DoomRunnerPlus is not needed.
//
// The file is in DoomRunner's format (couch-doom reads it as a launcher). doom-bridge keeps its
// engine list, IWAD folder and launch settings from its own configuration, and the presets it
// syncs; any presets imported from DoomRunnerPlus stay as they were.
package standalone

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/config"
	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/portlaunch"
	"doom-bridge/internal/runner"
)

// Engines returns the configured ports that can be started, as DoomRunner engines.
func Engines(cfg config.Config) []runner.Engine {
	var out []runner.Engine
	for _, p := range cfg.Ports {
		if p.Name == "" || runner.ProgramProblem(p.Path) != "" {
			continue
		}
		fam := p.Family
		if fam == "" {
			fam = "PrBoom"
		}
		out = append(out, runner.Engine{Name: p.Name, Path: p.Path, Family: fam, ConfigDir: p.ConfigDir})
	}
	return out
}

// Open returns the document presets are written to: DoomRunnerPlus's file normally, or in
// standalone mode doom-bridge's own file, created or refreshed from the configuration.
func Open(cfg config.Config) (*runner.Doc, error) {
	if !cfg.Standalone {
		if cfg.OptionsPath == "" || !fsutil.Exists(cfg.OptionsPath) {
			return nil, errors.New("DoomRunnerPlus options.json not found (" + cfg.OptionsPath + "); set it in Settings, or switch to standalone mode")
		}
		return runner.Load(cfg.OptionsPath)
	}
	path := cfg.StandalonePath()
	var doc *runner.Doc
	if fsutil.Exists(path) {
		var err error
		if doc, err = runner.Load(path); err != nil {
			return nil, err
		}
	} else {
		doc = runner.NewDoc(path)
	}
	engines := Engines(cfg)
	if len(engines) == 0 {
		return nil, errors.New("no source port is set up: open Settings > Source ports and press Scan this device")
	}
	if cfg.IWADDir == "" && doc.IWADDir() == "" {
		return nil, errors.New("set the IWAD folder in Settings first (the folder with DOOM2.WAD and friends)")
	}
	doc.SetEngines(engines)
	if cfg.IWADDir != "" {
		doc.SetIWADDir(cfg.IWADDir)
	}
	return doc, nil
}

// Import copies DoomRunnerPlus's options file to doom-bridge's own file (once; an existing one
// is kept) and returns a configuration that has the ports and IWAD folder it contained.
// Ports already configured keep their settings.
func Import(cfg config.Config) (config.Config, error) {
	old, err := runner.Load(cfg.OptionsPath)
	if err != nil {
		return cfg, err
	}
	if !old.UsesAbsolutePaths() {
		return cfg, errors.New("DoomRunnerPlus is set to store relative paths, so its presets cannot be copied to another folder; enable absolute paths there first")
	}
	for _, e := range old.Engines() {
		if cfg.PortByName(e.Name) != nil {
			continue
		}
		fam := e.Family
		if fam == "" {
			fam = runner.GuessFamily(e.Path)
		}
		cfg.Ports = append(cfg.Ports, config.Port{Name: e.Name, Path: e.Path, Family: fam, ConfigDir: e.ConfigDir})
	}
	if cfg.IWADDir == "" {
		cfg.IWADDir = old.IWADDir()
	}
	if dst := cfg.StandalonePath(); !fsutil.Exists(dst) {
		if err := old.WriteCopy(dst); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

// Scan adds the source ports found on this device to the configuration (existing entries are
// left as they are) and returns the names added.
func Scan(cfg config.Config) (config.Config, []string) {
	home := fsutil.Home()
	var added []string
	for _, f := range runner.ScanPorts(home, filepath.SplitList(os.Getenv("PATH"))) {
		if cfg.PortByName(f.Name) != nil {
			continue
		}
		cfg.Ports = append(cfg.Ports, config.Port{Name: f.Name, Path: f.Path, Family: f.Family, ConfigDir: f.ConfigDir})
		added = append(added, f.Name)
	}
	return cfg, added
}

// AddPort adds a program by path, guessing its name, family and config folder.
func AddPort(cfg config.Config, path string) (config.Config, error) {
	path = strings.TrimSpace(path)
	if why := runner.ProgramProblem(path); why != "" {
		return cfg, errors.New(why)
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if cfg.PortByName(name) != nil {
		return cfg, errors.New(name + " is already in the list")
	}
	fam := runner.GuessFamily(name)
	if fam == "" {
		fam = "PrBoom"
	}
	cfg.Ports = append(cfg.Ports, config.Port{Name: name, Path: path, Family: fam, ConfigDir: runner.ConfigDirFor(fsutil.Home(), name)})
	return cfg, nil
}

// Finish applies the launch settings to the document's own presets and the default port.
func Finish(doc *runner.Doc, cfg config.Config, engineName string, owned []string) {
	portlaunch.Apply(doc, cfg, cfg.PortByName(engineName), owned)
}
