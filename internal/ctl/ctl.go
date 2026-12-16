// Package ctl holds the screen-independent logic shared by the window and the web page:
// settings, listing collections and running a sync in the background.
package ctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"doom-bridge/internal/config"
	"doom-bridge/internal/couchdoom"
	"doom-bridge/internal/dwm"
	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/portlaunch"
	"doom-bridge/internal/runner"
	"doom-bridge/internal/savesync"
	"doom-bridge/internal/standalone"
	"doom-bridge/internal/state"
	"doom-bridge/internal/syncer"
)

// Job is a snapshot of the current or last sync.
type Job struct {
	Running  bool     `json:"running"`
	Finished bool     `json:"finished"`
	Log      []string `json:"log"`
	Done     int64    `json:"done"`
	Total    int64    `json:"total"`
	Error    string   `json:"error,omitempty"`
	Synced   int      `json:"synced"`
	Skipped  int      `json:"skipped"`
}

type Controller struct {
	CfgPath  string
	OnChange func() // called (without locks held) when the job changes; may be nil

	mu     sync.Mutex
	cfg    config.Config
	job    Job
	cancel context.CancelFunc
}

func New(cfgPath string, cfg *config.Config) *Controller {
	return &Controller{CfgPath: cfgPath, cfg: *cfg}
}

func (c *Controller) changed() {
	if c.OnChange != nil {
		c.OnChange()
	}
}

// Config returns a copy of the current settings.
func (c *Controller) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// Update applies fn to the settings, fills defaults and saves them.
func (c *Controller) Update(fn func(*config.Config)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := c.cfg
	fn(&next)
	next.ApplyDefaults()
	if err := next.Save(c.CfgPath); err != nil {
		return err
	}
	c.cfg = next
	return nil
}

// Collections lists the server's collections.
func (c *Controller) Collections(ctx context.Context) ([]dwm.Collection, error) {
	cfg := c.Config()
	if cfg.ServerURL == "" || cfg.Token == "" {
		return nil, errors.New("set the server URL and token in Settings first")
	}
	cl := dwm.New(cfg.ServerURL, cfg.Token)
	cols, err := cl.Collections(ctx)
	if err != nil {
		return nil, err
	}
	// Count only maps that have a published release, since the others cannot be downloaded.
	if released, err := cl.ReleasedPackageIDs(ctx); err == nil {
		for i := range cols {
			kept := cols[i].PackageIDs[:0:0]
			for _, id := range cols[i].PackageIDs {
				if released[id] {
					kept = append(kept, id)
				}
			}
			cols[i].PackageIDs = kept
		}
	}
	return cols, nil
}

// Selected returns the collection IDs chosen at the last sync.
func (c *Controller) Selected() []string {
	st, err := state.Load(config.DataDir())
	if err != nil {
		return nil
	}
	return st.Selected
}

// Job returns a snapshot of the sync state.
func (c *Controller) Job() Job {
	c.mu.Lock()
	defer c.mu.Unlock()
	j := c.job
	j.Log = append([]string(nil), c.job.Log...)
	return j
}

func (c *Controller) mutate(fn func(*Job)) {
	c.mu.Lock()
	fn(&c.job)
	c.mu.Unlock()
	c.changed()
}

// Cancel stops a running sync.
func (c *Controller) Cancel() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	c.mu.Unlock()
}

// Start begins a sync in the background; it fails if one is already running.
func (c *Controller) Start(selected []string, deleteFiles bool) error {
	c.mu.Lock()
	if c.job.Running {
		c.mu.Unlock()
		return errors.New("a sync is already running")
	}
	st, err := state.Load(config.DataDir())
	if err != nil {
		c.mu.Unlock()
		return err
	}
	cfg := c.cfg
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.job = Job{Running: true}
	c.mu.Unlock()
	c.changed()

	go func() {
		defer cancel()
		deps := syncer.Deps{
			Cfg: &cfg, Client: dwm.New(cfg.ServerURL, cfg.Token), State: st, DeleteFiles: deleteFiles,
			LocateCouchDoom: func() (string, string) {
				return couchdoom.Locate(fsutil.Home(), filepath.SplitList(os.Getenv("PATH")))
			},
			Log:      func(m string) { c.mutate(func(j *Job) { j.Log = append(j.Log, m) }) },
			Progress: func(n int64) { c.mutate(func(j *Job) { j.Done += n }) },
			Total:    func(n int64) { c.mutate(func(j *Job) { j.Total = n }) },
		}
		res, err := syncer.Sync(ctx, deps, selected)
		c.mutate(func(j *Job) {
			j.Running, j.Finished = false, true
			if res != nil {
				j.Synced, j.Skipped = res.Synced, res.Skipped
			}
			if err != nil {
				j.Error = err.Error()
			}
		})
	}()
	return nil
}

// SaveDevices lists the devices that have saves on the server.
func (c *Controller) SaveDevices(ctx context.Context) ([]dwm.SaveDevice, error) {
	cfg := c.Config()
	if cfg.ServerURL == "" || cfg.SavesToken == "" {
		return nil, errors.New("set the server URL and the saves token in Settings first")
	}
	return dwm.NewSaves(cfg.ServerURL, cfg.SavesToken).Devices(ctx)
}

// CheckSaves reports, without changing anything, what a saves sync would do. It returns ok=false
// when saves sync is not set up.
func (c *Controller) CheckSaves(ctx context.Context) (p savesync.Pending, ok bool, err error) {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if cfg.ServerURL == "" || cfg.SavesToken == "" {
		return p, false, nil
	}
	st, err := state.Load(config.DataDir())
	if err != nil {
		return p, true, err
	}
	p, err = savesync.Check(ctx, savesync.Deps{Cfg: &cfg, API: dwm.NewSaves(cfg.ServerURL, cfg.SavesToken), State: st})
	return p, true, err
}

// RunningPort returns the name of a configured source port that is running right now, or "".
// Saves are not synced while one is, because its files may be half written.
func RunningPort(cfg config.Config) string {
	for _, p := range cfg.Ports {
		name := strings.ToLower(filepath.Base(p.Path))
		if name == "." || name == "" {
			continue
		}
		if len(name) > 15 { // the kernel truncates process names to 15 characters
			name = name[:15]
		}
		if runner.ProcessRunning(name) {
			return p.Name
		}
	}
	return ""
}

// StartSaves syncs saves and config files with the server in the background. With pullFrom set
// it copies that other device's files here instead. It shares the job log with Start.
func (c *Controller) StartSaves(pullFrom string) error {
	c.mu.Lock()
	if c.job.Running {
		c.mu.Unlock()
		return errors.New("a sync is already running")
	}
	cfg := c.cfg
	if cfg.ServerURL == "" || cfg.SavesToken == "" {
		c.mu.Unlock()
		return errors.New("set the server URL and the saves token in Settings first")
	}
	if p := RunningPort(cfg); p != "" {
		c.mu.Unlock()
		return fmt.Errorf("%s is running; close it before syncing saves", p)
	}
	st, err := state.Load(config.DataDir())
	if err != nil {
		c.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.job = Job{Running: true}
	c.mu.Unlock()
	c.changed()

	go func() {
		defer cancel()
		deps := savesync.Deps{
			Cfg: &cfg, API: dwm.NewSaves(cfg.ServerURL, cfg.SavesToken), State: st,
			Log: func(m string) { c.mutate(func(j *Job) { j.Log = append(j.Log, m) }) },
		}
		var res *savesync.Result
		var err error
		if pullFrom != "" {
			res, err = savesync.Pull(ctx, deps, pullFrom)
		} else {
			res, err = savesync.Sync(ctx, deps)
		}
		if err == nil {
			err = st.Save()
		}
		c.mutate(func(j *Job) {
			j.Running, j.Finished = false, true
			if res != nil {
				j.Synced, j.Skipped = res.Uploaded+res.Downloaded, res.Conflicts
				for _, w := range res.Warnings {
					j.Log = append(j.Log, "Warning: "+w)
				}
				j.Log = append(j.Log, fmt.Sprintf("Saves: %d uploaded, %d downloaded, %d conflict(s), %d unchanged",
					res.Uploaded, res.Downloaded, res.Conflicts, res.Unchanged))
			}
			if err != nil {
				j.Error = err.Error()
			}
		})
	}()
	return nil
}

// UpdateLauncherEntries writes the per-source-port launcher files and lists them in couch-doom,
// using the groups of the last sync. It returns the engine names written and any note.
func (c *Controller) UpdateLauncherEntries() (portlaunch.Result, error) {
	cfg := c.Config()
	doc, err := standalone.Open(cfg)
	if err != nil {
		return portlaunch.Result{}, err
	}
	st, err := state.Load(config.DataDir())
	if err != nil {
		return portlaunch.Result{}, err
	}
	owned := append(append([]string{}, st.Groups...), cfg.Section)
	// The base file is doom-bridge's own: bring its settings up to date too.
	name := ""
	if id, err := doc.PickEngine(cfg.Engine); err == nil {
		for _, e := range doc.Engines() {
			if e.ID == id {
				name = e.Name
			}
		}
	}
	standalone.Finish(doc, cfg, name, owned)
	if err := doc.Save(); err != nil {
		return portlaunch.Result{}, err
	}
	return portlaunch.Update(doc, cfg, owned)
}

// ScanPorts looks for source ports on this device and adds the new ones to the list.
func (c *Controller) ScanPorts() ([]string, error) {
	cfg, added := standalone.Scan(c.Config())
	return added, c.Update(func(n *config.Config) { n.Ports = cfg.Ports })
}

// AddPort adds a source port program by path.
func (c *Controller) AddPort(path string) error {
	cfg, err := standalone.AddPort(c.Config(), path)
	if err != nil {
		return err
	}
	return c.Update(func(n *config.Config) { n.Ports = cfg.Ports })
}

// ImportFromDoomRunner copies the ports, IWAD folder and presets of DoomRunnerPlus's options
// file into doom-bridge's own settings and presets file.
func (c *Controller) ImportFromDoomRunner() error {
	cfg, err := standalone.Import(c.Config())
	if err != nil {
		return err
	}
	return c.Update(func(n *config.Config) { n.Ports, n.IWADDir = cfg.Ports, cfg.IWADDir })
}
