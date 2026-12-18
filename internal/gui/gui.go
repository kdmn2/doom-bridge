// Package gui is the native touch-friendly window used in Game Mode.
package gui

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"fps-bridge/internal/bmm"
	"fps-bridge/internal/config"
	"fps-bridge/internal/couchdoom"
	"fps-bridge/internal/ctl"
	"fps-bridge/internal/runner"
	"fps-bridge/internal/savesync"
	"fps-bridge/internal/standalone"
	"fps-bridge/internal/update"
)

type screen int

const (
	screenMain screen = iota
	screenSettings
	screenPorts
	screenLaunch
	screenQuakeSettings
	screenQuakePlay
)

type field struct {
	label  string
	hint   string
	editor widget.Editor
	get    func(c ctlCfg) string
}

type ctlCfg struct{ ServerURL, Engine, DefaultIWAD, LibraryDir, OptionsPath, CouchDoomStateDir, CouchDoomPath, IWADDir, SavesDir, DeviceID, UIPercent string }

type ui struct {
	c     *ctl.Controller
	w     *app.Window
	th    *material.Theme
	scale float32

	fixedScale bool // FPS_BRIDGE_SCALE is set: do not follow the window size
	uiPercent  int  // the player's adjustment of the automatic scale
	screen     screen
	game       string // config.GameDoom or config.GameQuake
	theme      theme  // colours of the current game
	doomBtn    widget.Clickable
	quakeBtn   widget.Clickable
	playNav    widget.Clickable
	q          quakeUI
	gen        int // bumped on each reload, so a late answer for the other mode is dropped

	// collections
	cols      []bmm.Collection
	checks    map[string]*widget.Bool
	colsErr   string
	loading   bool
	colList   widget.List
	logList   widget.List
	allBtn    widget.Clickable
	noneBtn   widget.Clickable
	reloadBtn widget.Clickable
	delFiles  widget.Bool

	// self-update
	upd      *update.Release // newer release offered, nil if none
	updBusy  bool
	updDone  int64
	updErr   string
	updBtn   widget.Clickable
	laterBtn widget.Clickable

	// actions
	syncBtn        widget.Clickable
	savesBtn       widget.Clickable
	savesBannerBtn widget.Clickable
	savesPend      *savesync.Pending
	savesRecheck   bool
	pullBtn        widget.Clickable
	pullFrom       widget.Editor
	savesTok       widget.Editor
	savesSet       bool
	cancelBtn      widget.Clickable
	settings       widget.Clickable
	exitBtn        widget.Clickable
	findBtn        widget.Clickable
	openBtn        widget.Clickable
	sepSaves       widget.Bool
	autoSaves      widget.Bool
	deviceSaves    widget.Bool // saves in this device's own space instead of the shared one
	devHint        string
	launchBtn      widget.Clickable
	msg            string

	// settings
	fields    []*field
	token     widget.Editor
	tokenSet  bool
	saveBtn   widget.Clickable
	backBtn   widget.Clickable
	setList   widget.List
	engines   []runner.Engine // detected in DoomRunnerPlus's options.json
	engAuto   string          // engine used when none is chosen
	engChoice widget.Enum     // key: engine name, "" = automatic

	// settings sub-screens
	portsNav, launchNav, importBtn, scanBtn, addBtn, screenDone widget.Clickable
	allPorts, noPorts, applyPorts                               widget.Clickable
	portRows                                                    []*portUI
	portList, launchList                                        widget.List
	portStatus                                                  string
	addPath                                                     widget.Editor
	lPrefix, lArgs, lEnv, lResX, lResY, lMonitor                widget.Editor
	lBools                                                      [9]widget.Bool
	setStatus                                                   string
}

// Run opens the window and blocks until it is closed.
func Run(c *ctl.Controller) {
	u := &ui{c: c, checks: map[string]*widget.Bool{}, scale: 1.25}
	if v, err := strconv.ParseFloat(scaleEnv(), 32); err == nil && v > 0.3 && v < 5 {
		u.scale, u.fixedScale = float32(v), true
	}
	u.uiPercent = c.Config().UIPercent
	u.game = config.ParseGame(c.Config().Game)
	u.colList.Axis = layout.Vertical
	u.setList.Axis = layout.Vertical
	u.portList.Axis = layout.Vertical
	u.launchList.Axis = layout.Vertical
	u.addPath.SingleLine = true
	u.logList.Axis = layout.Vertical
	u.logList.ScrollToEnd = true // follow new lines until the user scrolls up
	u.th = material.NewTheme()
	u.applyTheme()
	u.th.TextSize = unit.Sp(18 * u.scale)
	mk := func(label, hint string, get func(ctlCfg) string) {
		f := &field{label: label, hint: hint, get: get}
		f.editor.SingleLine = true
		u.fields = append(u.fields, f)
	}
	mk("Server URL", "http://192.168.1.10:8080", func(c ctlCfg) string { return c.ServerURL })
	mk("Engine for new presets (blank = automatic)", "uzdoom", func(c ctlCfg) string { return c.Engine })
	mk("IWAD when a map names none (blank = DOOM2.WAD)", "DOOM2.WAD", func(c ctlCfg) string { return c.DefaultIWAD })
	mk("Download folder", "", func(c ctlCfg) string { return c.LibraryDir })
	mk("DoomRunnerPlus options.json (only used by the one-time import)", "", func(c ctlCfg) string { return c.OptionsPath })
	mk("couch-doom state folder (found automatically)", "", func(c ctlCfg) string { return c.CouchDoomStateDir })
	mk("couch-doom program (found automatically)", "", func(c ctlCfg) string { return c.CouchDoomPath })
	mk("IWAD folder (the folder with DOOM2.WAD and friends)", "/home/deck/Documents/doom/iwad", func(c ctlCfg) string { return c.IWADDir })
	mk("Saves folder (empty: <download folder>/saves; may use ~, <package> and <port>)", "~/Documents/games/doom/saves/<package>/<port>", func(c ctlCfg) string { return c.SavesDir })
	mk("This device's name on the server (letters, digits, hyphens)", "steamdeck", func(c ctlCfg) string { return c.DeviceID })
	mk("Interface size in % (empty: fitted to the screen; 50 to 200)", "100", func(c ctlCfg) string { return c.UIPercent })
	u.pullFrom.SingleLine = true
	u.savesTok.SingleLine = true
	u.savesTok.Mask = '•'
	u.token.SingleLine = true
	u.token.Mask = '•'
	u.loadSettings()

	go func() {
		u.w = new(app.Window)
		u.w.Option(app.Title("FPS Bridge"), app.Size(unit.Dp(1280), unit.Dp(800)))
		c.OnChange = func() { u.w.Invalidate() }
		u.checkUpdate()
		if cfg0 := c.Config(); cfg0.AutoSyncSaves && cfg0.ServerURL != "" && cfg0.SavesToken != "" {
			if err := c.StartSaves(""); err != nil {
				msg := "Saves were not synced automatically: " + err.Error()
				pending <- func() { u.msg = msg }
			}
			pending <- func() { u.savesRecheck = true }
		} else {
			u.checkSaves()
		}
		cfg := c.Config()
		if cfg.ServerURL == "" || cfg.Token == "" {
			u.screen = screenSettings
		} else {
			u.reload()
		}
		if err := u.loop(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// checkUpdate looks for a newer release in the background and offers it on the main screen.
func (u *ui) checkUpdate() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rel, err := update.Check(ctx, update.Version)
		if err != nil || rel == nil {
			return // offline or no release: stay quiet
		}
		pending <- func() { u.upd = rel }
		u.w.Invalidate()
	}()
}

// checkSaves compares the saves with the server in the background and shows a banner when they differ.
func (u *ui) checkSaves() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		p, ok, err := u.c.CheckSaves(ctx)
		hint := ""
		if ok {
			if devs, derr := u.c.SaveDevices(ctx); derr == nil && len(devs) > 0 {
				var parts []string
				for _, d := range devs {
					s := fmt.Sprintf("%s (%d files", d.DeviceID, d.FileCount)
					if len(d.LastUploadAt) >= 16 {
						s += ", last upload " + strings.Replace(d.LastUploadAt[:16], "T", " ", 1)
					}
					parts = append(parts, s+")")
				}
				hint = "Devices on the server: " + strings.Join(parts, "; ")
			}
		}
		pending <- func() {
			u.devHint = hint
			if !ok || err != nil || p.None() {
				u.savesPend = nil
			} else {
				u.savesPend = &p
			}
		}
		u.w.Invalidate()
	}()
}

func (u *ui) savesBanner(gtx layout.Context, running bool) layout.Dimensions {
	p := u.savesPend
	if p == nil {
		return layout.Dimensions{}
	}
	var parts []string
	if p.ToUpload > 0 {
		parts = append(parts, fmt.Sprintf("%d to upload to the server", p.ToUpload))
	}
	if p.ToDownload > 0 {
		parts = append(parts, fmt.Sprintf("%d to download from the server", p.ToDownload))
	}
	if p.Conflicts > 0 {
		parts = append(parts, fmt.Sprintf("%d changed on both sides", p.Conflicts))
	}
	msg := "Unsynced saves: " + strings.Join(parts, ", ") + "."
	return layout.Inset{Bottom: u.dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.label(msg, green, 16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &u.savesBannerBtn, "Sync saves", true, !running)
			}),
		)
	})
}

// installUpdate downloads and installs the offered release, then restarts into it.
func (u *ui) installUpdate() {
	rel := u.upd
	u.updBusy, u.updErr, u.updDone = true, "", 0
	go func() {
		err := update.Apply(context.Background(), rel, func(n int64) {
			pending <- func() { u.updDone = n }
			u.w.Invalidate()
		})
		if err == nil {
			err = update.Restart() // only returns on failure
		}
		pending <- func() { u.updBusy, u.updErr = false, "Update failed: "+err.Error() }
		u.w.Invalidate()
	}()
}

func (u *ui) updateBanner(gtx layout.Context, running bool) layout.Dimensions {
	if u.upd == nil {
		return layout.Dimensions{}
	}
	return layout.Inset{Bottom: u.dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		msg := fmt.Sprintf("New version %s available (you have %s). Update now?", u.upd.Tag, update.Version)
		switch {
		case u.updBusy:
			msg = fmt.Sprintf("Downloading %s… %s of %s", u.upd.Tag, fmtBytes(u.updDone), fmtBytes(u.upd.Size))
		case u.updErr != "":
			msg = u.updErr
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.label(msg, green, 16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.updBusy {
					return layout.Dimensions{}
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.updBtn, "Update", true, !running)
					}),
					layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.laterBtn, "Later", false, true)
					}),
				)
			}),
		)
	})
}

// rescale fits text and controls to the window, whatever the screen's resolution.
func (u *ui) rescale(size image.Point, pxPerDp float32) {
	if !u.fixedScale && pxPerDp > 0 {
		u.scale = config.UIScale(float32(size.X)/pxPerDp, float32(size.Y)/pxPerDp, u.uiPercent)
	}
	u.th.TextSize = unit.Sp(18 * u.scale)
	u.th.FingerSize = u.dp(38)
}

func (u *ui) dp(v float32) unit.Dp { return unit.Dp(v * u.scale) }

func (u *ui) loadSettings() {
	cfg := u.c.Config()
	cc := ctlCfg{cfg.ServerURL, cfg.Engine, cfg.DefaultIWAD, cfg.LibraryDir, cfg.OptionsPath, cfg.CouchDoomStateDir, cfg.CouchDoomPath, cfg.IWADDir, cfg.SavesDir, cfg.DeviceID, ""}
	if cfg.UIPercent > 0 {
		cc.UIPercent = strconv.Itoa(cfg.UIPercent)
	}
	u.sepSaves.Value = !cfg.SharedSaves
	u.autoSaves.Value = cfg.AutoSyncSaves
	u.deviceSaves.Value = cfg.SaveSpace == "device"
	for _, f := range u.fields {
		f.editor.SetText(f.get(cc))
	}
	u.token.SetText("")
	u.tokenSet = cfg.Token != ""
	u.savesTok.SetText("")
	u.savesSet = cfg.SavesToken != ""
	u.detectEngines()
}

// saveSettings stores what is typed on the settings screen.
func (u *ui) saveSettings() error {
	vals := make([]string, len(u.fields))
	for i, f := range u.fields {
		vals[i] = strings.TrimSpace(f.editor.Text())
	}
	tok := strings.TrimSpace(u.token.Text())
	stok := strings.TrimSpace(u.savesTok.Text())
	percent := 0
	if v := strings.TrimSuffix(vals[10], "%"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 50 || n > 200 {
			return fmt.Errorf("interface size must be a number from 50 to 200, or empty")
		}
		percent = n
	}
	err := u.c.Update(func(c *config.Config) {
		c.UIPercent = percent
		c.ServerURL, c.Engine, c.DefaultIWAD, c.LibraryDir, c.OptionsPath, c.CouchDoomStateDir, c.CouchDoomPath, c.IWADDir, c.SavesDir = vals[0], vals[1], vals[2], vals[3], vals[4], vals[5], vals[6], vals[7], vals[8]
		c.DeviceID = vals[9]
		if stok != "" {
			c.SavesToken = stok
		}
		c.SharedSaves = !u.sepSaves.Value
		c.AutoSyncSaves = u.autoSaves.Value
		c.SaveSpace = ""
		if u.deviceSaves.Value {
			c.SaveSpace = "device"
		}
		if tok != "" {
			c.Token = tok
		}
	})
	if err != nil {
		return err
	}
	u.uiPercent = percent
	if len(u.c.Config().Ports) == 0 {
		u.c.ScanPorts() // nothing to launch with yet: look on this device
	}
	u.detectEngines()
	u.token.SetText("")
	u.tokenSet = u.c.Config().Token != ""
	u.savesTok.SetText("")
	u.savesSet = u.c.Config().SavesToken != ""
	return nil
}

// updateLauncherEntries writes one couch-doom launcher entry per source port right now.
func (u *ui) updateLauncherEntries() {
	// Save first so the checkbox and folders typed above are what gets used.
	if err := u.saveSettings(); err != nil {
		u.setStatus = "Could not save: " + err.Error()
		return
	}
	r, err := u.c.UpdateLauncherEntries()
	switch {
	case err != nil:
		u.setStatus = "Could not create launcher entries: " + err.Error()
	case r.Note != "":
		u.setStatus = r.Note
	default:
		u.setStatus = "couch-doom launchers: " + strings.Join(r.Written, ", ") + ". Use Choose launcher in couch-doom."
		if len(r.Skipped) > 0 {
			u.setStatus += " Left out: " + strings.Join(r.Skipped, "; ")
		}
	}
}

// findPorts scans this device for source ports; ports that are gone or not executable are dropped.
func (u *ui) findPorts() {
	added, err := u.c.ScanPorts()
	switch {
	case err != nil:
		u.setStatus = "Could not scan for source ports: " + err.Error()
	case len(added) == 0:
		u.setStatus = "No new source ports found on this device."
	default:
		u.setStatus = "Added: " + strings.Join(added, ", ")
	}
	u.detectEngines()
}

// detectEngines lists the source ports that are available on this device, so one can be picked.
func (u *ui) detectEngines() {
	u.engines, u.engAuto = nil, ""
	u.engines = standalone.Engines(u.c.Config())
	doc := runner.NewDoc("")
	doc.SetEngines(u.engines)
	if id, err := doc.PickEngine(""); err == nil {
		for _, e := range doc.Engines() {
			if e.ID == id {
				u.engAuto = e.Name
			}
		}
	}
	u.engChoice.Value = strings.TrimSpace(u.fields[1].editor.Text())
}

func (u *ui) reload() {
	u.gen++
	gen := u.gen
	u.loading, u.colsErr = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cols, err := u.c.Collections(ctx)
		sel := map[string]bool{}
		for _, id := range u.c.Selected() {
			sel[id] = true
		}
		// Applied on the UI goroutine's next frame via the shared fields; guarded by Invalidate order.
		u.apply(gen, cols, err, sel)
	}()
}

func (u *ui) apply(gen int, cols []bmm.Collection, err error, sel map[string]bool) {
	pending <- func() {
		if gen != u.gen {
			return // the mode changed meanwhile; a newer reload is on its way
		}
		u.loading = false
		if err != nil {
			u.colsErr = err.Error()
			return
		}
		u.cols = cols
		old := u.checks
		u.checks = map[string]*widget.Bool{}
		for _, col := range cols {
			b := &widget.Bool{}
			if o, ok := old[col.CollectionID]; ok {
				b.Value = o.Value
			} else {
				b.Value = sel[col.CollectionID]
			}
			u.checks[col.CollectionID] = b
		}
	}
	u.w.Invalidate()
}

// pending carries state changes made by background goroutines to the UI goroutine.
var pending = make(chan func(), 16)

func (u *ui) selected() []string {
	var ids []string
	for _, col := range u.cols {
		if b := u.checks[col.CollectionID]; b != nil && b.Value {
			ids = append(ids, col.CollectionID)
		}
	}
	return ids
}

func (u *ui) loop() error {
	var ops op.Ops
	tick := time.NewTicker(700 * time.Millisecond)
	defer tick.Stop()
	go func() {
		for range tick.C {
			if u.c.Job().Running {
				u.w.Invalidate()
			}
		}
	}()
	for {
		switch e := u.w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			for drained := false; !drained; {
				select {
				case fn := <-pending:
					fn()
				default:
					drained = true
				}
			}
			gtx := app.NewContext(&ops, e)
			paint.Fill(gtx.Ops, u.th.Palette.Bg)
			u.rescale(e.Size, e.Metric.PxPerDp)
			u.handle(gtx)
			layout.UniformInset(u.dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				switch u.screen {
				case screenSettings:
					return u.settingsView(gtx)
				case screenPorts:
					return u.portsView(gtx)
				case screenLaunch:
					return u.launchView(gtx)
				case screenQuakeSettings:
					return u.quakeSettingsView(gtx)
				case screenQuakePlay:
					return u.quakePlayView(gtx)
				}
				return u.mainView(gtx)
			})
			e.Frame(gtx.Ops)
		}
	}
}

func (u *ui) handle(gtx layout.Context) {
	u.handleScreens(gtx)
	u.handleQuake(gtx)
	for u.settings.Clicked(gtx) {
		u.loadSettings()
		u.setStatus = ""
		u.screen = screenSettings
		if u.quake() {
			u.loadQuakeSettings()
			u.screen = screenQuakeSettings
		}
	}
	for u.backBtn.Clicked(gtx) {
		u.screen = screenMain
		u.reload()
	}
	for u.saveBtn.Clicked(gtx) {
		if err := u.saveSettings(); err != nil {
			u.setStatus = "Could not save: " + err.Error()
		} else {
			u.setStatus = "Saved"
		}
	}
	for u.openBtn.Clicked(gtx) {
		if !u.c.Job().Running {
			if err := openProgram(u.c.Config().CouchDoomPath); err != nil {
				u.msg = "Could not start couch-doom: " + err.Error()
			}
		}
	}
	for u.launchBtn.Clicked(gtx) {
		u.updateLauncherEntries()
	}
	for u.findBtn.Clicked(gtx) {
		u.findPorts()
	}
	for u.exitBtn.Clicked(gtx) {
		if !u.c.Job().Running {
			u.w.Perform(system.ActionClose)
		}
	}
	if u.screen == screenSettings && u.engChoice.Update(gtx) {
		u.fields[1].editor.SetText(u.engChoice.Value)
	}
	for u.updBtn.Clicked(gtx) {
		if u.upd != nil && !u.updBusy && !u.c.Job().Running {
			u.installUpdate()
		}
	}
	for u.laterBtn.Clicked(gtx) {
		u.upd, u.updErr = nil, ""
	}
	for u.allBtn.Clicked(gtx) {
		for _, b := range u.checks {
			b.Value = true
		}
	}
	for u.noneBtn.Clicked(gtx) {
		for _, b := range u.checks {
			b.Value = false
		}
	}
	for u.reloadBtn.Clicked(gtx) {
		u.reload()
	}
	for u.syncBtn.Clicked(gtx) {
		if err := u.c.Start(u.selected(), u.delFiles.Value); err != nil {
			u.msg = err.Error()
		} else {
			u.msg = ""
		}
	}
	for u.savesBannerBtn.Clicked(gtx) {
		u.savesBtn.Click()
	}
	if u.savesRecheck && !u.c.Job().Running {
		u.savesRecheck = false
		u.checkSaves()
	}
	for u.savesBtn.Clicked(gtx) {
		u.savesPend, u.savesRecheck = nil, true
		if err := u.c.StartSaves(""); err != nil {
			u.msg = err.Error()
		} else {
			u.msg = ""
		}
	}
	for u.pullBtn.Clicked(gtx) {
		from := strings.TrimSpace(u.pullFrom.Text())
		if from == "" {
			u.msg = "Type the name of the device to pull from (see the server's Saves page)."
		} else if err := u.c.StartSaves(from); err != nil {
			u.msg = err.Error()
		} else {
			u.msg = ""
			u.savesPend, u.savesRecheck = nil, true
		}
	}
	for u.cancelBtn.Clicked(gtx) {
		u.c.Cancel()
	}
}

func (u *ui) button(gtx layout.Context, b *widget.Clickable, text string, primary, enabled bool) layout.Dimensions {
	btn := material.Button(u.th, b, text)
	btn.TextSize = unit.Sp(18 * u.scale)
	btn.Inset = layout.Inset{Top: u.dp(14), Bottom: u.dp(14), Left: u.dp(20), Right: u.dp(20)}
	if !primary {
		btn.Background = u.theme.button
	}
	if !enabled {
		gtx = gtx.Disabled()
	}
	return btn.Layout(gtx)
}

func (u *ui) label(text string, c color.NRGBA, size float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Label(u.th, unit.Sp(size*u.scale), text)
		l.Color = c
		return l.Layout(gtx)
	}
}

var (
	muted = color.NRGBA{R: 0x9a, G: 0x9a, B: 0xa4, A: 0xff}
	red   = color.NRGBA{R: 0xff, G: 0x6b, B: 0x5e, A: 0xff}
	green = color.NRGBA{R: 0x59, G: 0xc4, B: 0x7c, A: 0xff}
)

func fmtBytes(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.2f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d KB", n/1000)
}

//go:embed icon.png
var iconPNG []byte

var iconOp = func() paint.ImageOp {
	img, err := png.Decode(bytes.NewReader(iconPNG))
	if err != nil {
		return paint.ImageOp{}
	}
	return paint.NewImageOp(img)
}()

// logo draws the app icon at a square size of dp.
func (u *ui) logo(gtx layout.Context, dp float32) layout.Dimensions {
	px := gtx.Dp(u.dp(dp))
	if iconOp.Size().X == 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(image.Pt(px, px))
	return widget.Image{Src: iconOp, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
}

func (u *ui) mainView(gtx layout.Context) layout.Dimensions {
	job := u.c.Job()
	gap := layout.Spacer{Height: u.dp(10)}.Layout
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.logo(gtx, 40) }),
				layout.Rigid(layout.Spacer{Width: u.dp(10)}.Layout),
				layout.Rigid(u.label("FPS Bridge", u.theme.heading, 26)),
				layout.Rigid(layout.Spacer{Width: u.dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.modeSwitch(gtx, job.Running) }),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.settings, "Settings", false, !job.Running)
				}),
				layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.quake() {
						return layout.Inset{Right: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &u.playNav, "Play…", false, !job.Running)
						})
					}
					if p := u.c.Config().CouchDoomPath; p == "" || !fileExists(p) {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.openBtn, "Open couch-doom", false, !job.Running)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.exitBtn, "Exit", false, !job.Running)
				}))
		}),
		layout.Rigid(gap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.updateBanner(gtx, job.Running) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.savesBanner(gtx, job.Running) }),
		layout.Rigid(u.label("Pick the collections to keep on this device, then press Download / Sync.", muted, 15)),
		layout.Rigid(gap),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.collectionList(gtx, job.Running) }),
		layout.Rigid(gap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.allBtn, "Select all", false, !job.Running)
				}),
				layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.noneBtn, "None", false, !job.Running)
				}),
				layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.reloadBtn, "Reload", false, !job.Running)
				}),
			)
		}),
		layout.Rigid(gap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			text := "Also delete downloaded files of maps no longer selected"
			if u.quake() {
				text = "Also remove mods no longer selected (their saves are kept)"
			}
			cb := material.CheckBox(u.th, &u.delFiles, text)
			cb.TextSize = unit.Sp(15 * u.scale)
			cb.Size = u.dp(28)
			return cb.Layout(gtx)
		}),
		layout.Rigid(gap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.syncBtn, "Download / Sync", true, !job.Running)
				}),
				layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !job.Running {
						return layout.Dimensions{}
					}
					return u.button(gtx, &u.cancelBtn, "Cancel", false, true)
				}),
				layout.Rigid(layout.Spacer{Width: u.dp(14)}.Layout),
				layout.Flexed(1, u.statusLine(job)),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.c.Config().SavesToken == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.savesBtn, "Sync saves", false, !job.Running)
					}),
					layout.Rigid(layout.Spacer{Width: u.dp(14)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.editorRow(gtx, "Pull saves from another device (its name):", "", &u.pullFrom)
					}),
					layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.pullBtn, "Pull", false, !job.Running)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.devHint == "" || u.c.Config().SavesToken == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: u.dp(6)}.Layout(gtx, u.label(u.devHint, muted, 13))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !job.Running && !job.Finished || job.Total == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return material.ProgressBar(u.th, float32(job.Done)/float32(job.Total)).Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.logView(gtx, job) }),
	)
}

func (u *ui) statusLine(job ctl.Job) layout.Widget {
	switch {
	case u.msg != "":
		return u.label(u.msg, red, 15)
	case job.Running && job.Total > 0:
		return u.label(fmt.Sprintf("%s of %s", fmtBytes(job.Done), fmtBytes(job.Total)), muted, 16)
	case job.Running:
		return u.label("Working…", muted, 16)
	case job.Error != "":
		return u.label(job.Error, red, 15)
	case job.Finished:
		hint := "In couch-doom use Refresh list."
		if u.quake() {
			hint = "Mods are in " + u.c.Config().Quake.BaseDir + "; press Play…"
		}
		return u.label(fmt.Sprintf("Done: %d synced, %d skipped. %s", job.Synced, job.Skipped, hint), green, 16)
	}
	return func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
}

// list returns a list style with a wide, high-contrast scrollbar that is easy
// to grab with a finger.
func (u *ui) list(state *widget.List) material.ListStyle {
	l := material.List(u.th, state)
	l.Track.MajorPadding = u.dp(2)
	l.Track.MinorPadding = u.dp(3)
	l.Track.Color = u.theme.track
	l.Indicator.MinorWidth = u.dp(26)
	l.Indicator.CornerRadius = u.dp(13)
	l.Indicator.MajorMinLen = u.dp(64)
	l.Indicator.Color = u.theme.indicator
	l.Indicator.HoverColor = u.theme.fg
	return l
}

func (u *ui) logView(gtx layout.Context, job ctl.Job) layout.Dimensions {
	if len(job.Log) == 0 {
		return layout.Dimensions{}
	}
	lines := job.Log
	return layout.Inset{Top: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(u.dp(84))
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		return u.list(&u.logList).Layout(gtx, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
			return u.label(lines[i], muted, 13)(gtx)
		})
	})
}

func (u *ui) collectionList(gtx layout.Context, busy bool) layout.Dimensions {
	switch {
	case u.loading:
		return u.label("Loading collections…", muted, 16)(gtx)
	case u.colsErr != "":
		return u.label(u.colsErr, red, 16)(gtx)
	case len(u.cols) == 0:
		if u.quake() {
			return u.label("No collections with Quake mods on the server yet.", muted, 16)(gtx)
		}
		return u.label("No collections on the server yet.", muted, 16)(gtx)
	}
	if busy {
		gtx = gtx.Disabled()
	}
	return u.list(&u.colList).Layout(gtx, len(u.cols), func(gtx layout.Context, i int) layout.Dimensions {
		col := u.cols[i]
		b := u.checks[col.CollectionID]
		plural := "s"
		if len(col.PackageIDs) == 1 {
			plural = ""
		}
		return layout.Inset{Bottom: u.dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			noun := "map"
			if u.quake() {
				noun = "mod"
			}
			cb := material.CheckBox(u.th, b, fmt.Sprintf("%s  ·  %d %s%s", col.Name, len(col.PackageIDs), noun, plural))
			cb.TextSize = unit.Sp(19 * u.scale)
			cb.Size = u.dp(34)
			return layout.Inset{Top: u.dp(4), Bottom: u.dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if col.Description == "" {
					return cb.Layout(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(cb.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: u.dp(44)}.Layout(gtx, u.label(col.Description, muted, 14))
					}),
				)
			})
		})
	})
}

func (u *ui) settingsView(gtx layout.Context) layout.Dimensions {
	rows := []layout.Widget{u.label("Settings", u.theme.heading, 26)}
	for i, f := range u.fields {
		f := f
		if i == 1 && len(u.engines) > 0 {
			rows = append(rows, u.engineChooser)
			continue
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.editorRow(gtx, f.label, f.hint, &f.editor)
		})
	}
	// Beta: insert the scan button right after the engine row.
	at := 3 // title, server URL, engine row
	if at > len(rows) {
		at = len(rows)
	}
	scan := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &u.findBtn, "Find source ports on this device", false, true)
			}),
			layout.Rigid(u.label("Adds ports found in ~/Apps, ~/Games, ~/Documents, ~/.local/bin and PATH, and drops listed ports that are gone or not executable.", muted, 13)),
		)
	}
	rows = append(rows[:at], append([]layout.Widget{scan}, rows[at:]...)...)
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(u.th, &u.autoSaves, "Sync saves automatically when FPS Bridge opens (needs the saves token)")
		cb.TextSize = unit.Sp(16 * u.scale)
		cb.Size = u.dp(28)
		return cb.Layout(gtx)
	})
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(u.th, &u.deviceSaves, "Keep this device's saves apart (off: all devices share one save space, so the next device continues where you left off)")
		cb.TextSize = unit.Sp(16 * u.scale)
		cb.Size = u.dp(28)
		return cb.Layout(gtx)
	})
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(u.th, &u.sepSaves, "Keep each map's saved games in its own folder (applies at the next sync)")
		cb.TextSize = unit.Sp(16 * u.scale)
		cb.Size = u.dp(28)
		return cb.Layout(gtx)
	})
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &u.launchBtn, "Create launcher entries now", false, true)
			}),
			layout.Rigid(u.label("Writes <download folder>/launchers/<port>.json and lists them under Choose launcher in couch-doom, so you pick the source port there.", muted, 13)),
		)
	})
	rows = append(rows, u.card(u.stack(
		u.label("Presets are written to <download folder>/launchers/doom-bridge.json, next to one file per source port; couch-doom lists them under Choose launcher. Ports come from the Source ports screen.", muted, 13),
		func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &u.importBtn, "One-time import of ports, IWAD folder and presets from DoomRunnerPlus", false, true)
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.portsNav, "Source ports…", false, true)
				}),
				layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.launchNav, "Launch settings…", false, true)
				}),
			)
		},
	)))
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		label := "API token"
		if u.tokenSet {
			label += " (saved; leave blank to keep)"
		}
		return u.editorRow(gtx, label, "", &u.token)
	})
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		label := "Saves token (from the server's API page; enables save sync)"
		if u.savesSet {
			label += " (saved; leave blank to keep)"
		}
		return u.editorRow(gtx, label, "", &u.savesTok)
	})
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &u.saveBtn, "Save", true, true) }),
			layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &u.backBtn, "Back", false, true) }),
			layout.Rigid(layout.Spacer{Width: u.dp(14)}.Layout),
			layout.Flexed(1, u.label(u.setStatus, muted, 15)),
		)
	})
	return u.list(&u.setList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: u.dp(12)}.Layout(gtx, rows[i])
	})
}

// engineChooser lists the source ports found in DoomRunnerPlus as radio buttons.
func (u *ui) engineChooser(gtx layout.Context) layout.Dimensions {
	radio := func(key, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			r := material.RadioButton(u.th, &u.engChoice, key, text)
			r.TextSize = unit.Sp(17 * u.scale)
			r.Size = u.dp(28)
			return layout.Inset{Top: u.dp(4), Bottom: u.dp(4)}.Layout(gtx, r.Layout)
		})
	}
	auto := "Automatic"
	if u.engAuto != "" {
		auto += " (" + u.engAuto + ")"
	}
	children := []layout.FlexChild{
		layout.Rigid(u.label("Engine for new presets (source ports found in DoomRunnerPlus)", muted, 14)),
		radio("", auto),
	}
	known := false
	for _, e := range u.engines {
		label := e.Name
		if e.Family != "" {
			label += "  ·  " + e.Family
		}
		children = append(children, radio(e.Name, label))
		known = known || e.Name == u.engChoice.Value
	}
	if v := u.engChoice.Value; v != "" && !known {
		children = append(children, radio(v, v+"  (not available on this device)"))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ui) editorRow(gtx layout.Context, label, hint string, ed *widget.Editor) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.label(label, muted, 14)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			e := material.Editor(u.th, ed, hint)
			e.TextSize = unit.Sp(18 * u.scale)
			return layout.Inset{Top: u.dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return widget.Border{Color: muted, Width: unit.Dp(1), CornerRadius: u.dp(6)}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(u.dp(10)).Layout(gtx, e.Layout)
					})
			})
		}),
	)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// openProgram runs couch-doom and comes back to FPS Bridge when it closes. This process is
// replaced by a shell that waits for couch-doom and then starts the bridge again, so Game Mode
// (which tracks this process) stays with it, and the new window checks the saves afresh.
func openProgram(path string) error {
	path, err := couchdoom.Program(path)
	if err != nil {
		return err
	}
	self := os.Getenv("APPIMAGE") // inside an AppImage the executable's own path does not last
	if self == "" {
		if self, err = os.Executable(); err != nil {
			return err
		}
	}
	self, err = filepath.Abs(self)
	if err != nil {
		return err
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a program", path)
	}
	wd, _ := os.Getwd()
	if err := os.Chdir(filepath.Dir(path)); err != nil {
		return err
	}
	const script = `"$1"; cd "$2"; shift 2; exec "$@"`
	args := append([]string{"sh", "-c", script, "sh", path, wd, self}, os.Args[1:]...)
	if err := syscall.Exec("/bin/sh", args, os.Environ()); err != nil {
		_ = os.Chdir(wd)
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// shQuote quotes s for sh.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// handOver replaces this process with a shell that runs this program with args (with the same
// flags this window was started with, so the same config is used), waits for it, and then starts
// the window again, like openProgram does for couch-doom.
func handOver(args []string) error {
	self := os.Getenv("APPIMAGE")
	if self == "" {
		var err error
		if self, err = os.Executable(); err != nil {
			return err
		}
	}
	self, err := filepath.Abs(self)
	if err != nil {
		return err
	}
	quote := func(words []string) string {
		q := make([]string, len(words))
		for i, w := range words {
			q[i] = shQuote(w)
		}
		return strings.Join(q, " ")
	}
	again := append([]string{self}, os.Args[1:]...)
	run := append(append([]string{}, again...), args...)
	script := quote(run) + "; exec " + quote(again)
	return syscall.Exec("/bin/sh", []string{"sh", "-c", script}, os.Environ())
}

// scaleEnv is FPS_BRIDGE_SCALE, or DOOM_BRIDGE_SCALE as set before the rename to fps-bridge.
func scaleEnv() string {
	if v := os.Getenv("FPS_BRIDGE_SCALE"); v != "" {
		return v
	}
	return os.Getenv("DOOM_BRIDGE_SCALE")
}
