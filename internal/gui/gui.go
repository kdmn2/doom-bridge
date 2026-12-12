// Package gui is the native touch-friendly window used in Game Mode.
package gui

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"doom-bridge/internal/config"
	"doom-bridge/internal/ctl"
	"doom-bridge/internal/dwm"
)

type screen int

const (
	screenMain screen = iota
	screenSettings
)

type field struct {
	label  string
	hint   string
	editor widget.Editor
	get    func(c ctlCfg) string
}

type ctlCfg struct{ ServerURL, Engine, DefaultIWAD, LibraryDir, OptionsPath, CouchDoomStateDir string }

type ui struct {
	c      *ctl.Controller
	w      *app.Window
	th     *material.Theme
	scale  float32
	screen screen

	// collections
	cols      []dwm.Collection
	checks    map[string]*widget.Bool
	colsErr   string
	loading   bool
	colList   widget.List
	allBtn    widget.Clickable
	noneBtn   widget.Clickable
	reloadBtn widget.Clickable
	delFiles  widget.Bool

	// actions
	syncBtn   widget.Clickable
	cancelBtn widget.Clickable
	settings  widget.Clickable
	msg       string

	// settings
	fields    []*field
	token     widget.Editor
	tokenSet  bool
	saveBtn   widget.Clickable
	backBtn   widget.Clickable
	setList   widget.List
	setStatus string
}

// Run opens the window and blocks until it is closed.
func Run(c *ctl.Controller) {
	u := &ui{c: c, checks: map[string]*widget.Bool{}, scale: 1.25}
	if v, err := strconv.ParseFloat(os.Getenv("DOOM_BRIDGE_SCALE"), 32); err == nil && v > 0.3 && v < 5 {
		u.scale = float32(v)
	}
	u.colList.Axis = layout.Vertical
	u.setList.Axis = layout.Vertical
	u.th = material.NewTheme()
	u.th.Palette = material.Palette{
		Bg: color.NRGBA{R: 0x17, G: 0x17, B: 0x1a, A: 0xff}, Fg: color.NRGBA{R: 0xec, G: 0xec, B: 0xf0, A: 0xff},
		ContrastBg: color.NRGBA{R: 0xc2, G: 0x3b, B: 0x30, A: 0xff}, ContrastFg: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff},
	}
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
	mk("DoomRunnerPlus options.json", "", func(c ctlCfg) string { return c.OptionsPath })
	mk("couch-doom state folder", "", func(c ctlCfg) string { return c.CouchDoomStateDir })
	u.token.SingleLine = true
	u.token.Mask = '•'
	u.loadSettings()

	go func() {
		u.w = new(app.Window)
		u.w.Option(app.Title("Doom Bridge"), app.Size(unit.Dp(1100), unit.Dp(700)))
		c.OnChange = func() { u.w.Invalidate() }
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

func (u *ui) dp(v float32) unit.Dp { return unit.Dp(v * u.scale) }

func (u *ui) loadSettings() {
	cfg := u.c.Config()
	cc := ctlCfg{cfg.ServerURL, cfg.Engine, cfg.DefaultIWAD, cfg.LibraryDir, cfg.OptionsPath, cfg.CouchDoomStateDir}
	for _, f := range u.fields {
		f.editor.SetText(f.get(cc))
	}
	u.token.SetText("")
	u.tokenSet = cfg.Token != ""
}

func (u *ui) reload() {
	if u.loading {
		return
	}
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
		u.apply(cols, err, sel)
	}()
}

func (u *ui) apply(cols []dwm.Collection, err error, sel map[string]bool) {
	pending <- func() {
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
			u.handle(gtx)
			layout.UniformInset(u.dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if u.screen == screenSettings {
					return u.settingsView(gtx)
				}
				return u.mainView(gtx)
			})
			e.Frame(gtx.Ops)
		}
	}
}

func (u *ui) handle(gtx layout.Context) {
	for u.settings.Clicked(gtx) {
		u.loadSettings()
		u.setStatus = ""
		u.screen = screenSettings
	}
	for u.backBtn.Clicked(gtx) {
		u.screen = screenMain
		u.reload()
	}
	for u.saveBtn.Clicked(gtx) {
		vals := make([]string, len(u.fields))
		for i, f := range u.fields {
			vals[i] = strings.TrimSpace(f.editor.Text())
		}
		tok := strings.TrimSpace(u.token.Text())
		err := u.c.Update(func(c *config.Config) {
			c.ServerURL, c.Engine, c.DefaultIWAD, c.LibraryDir, c.OptionsPath, c.CouchDoomStateDir = vals[0], vals[1], vals[2], vals[3], vals[4], vals[5]
			if tok != "" {
				c.Token = tok
			}
		})
		if err != nil {
			u.setStatus = "Could not save: " + err.Error()
		} else {
			u.setStatus = "Saved"
			u.token.SetText("")
			u.tokenSet = u.c.Config().Token != ""
		}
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
	for u.cancelBtn.Clicked(gtx) {
		u.c.Cancel()
	}
}

func (u *ui) button(gtx layout.Context, b *widget.Clickable, text string, primary, enabled bool) layout.Dimensions {
	btn := material.Button(u.th, b, text)
	btn.TextSize = unit.Sp(18 * u.scale)
	btn.Inset = layout.Inset{Top: u.dp(14), Bottom: u.dp(14), Left: u.dp(20), Right: u.dp(20)}
	if !primary {
		btn.Background = color.NRGBA{R: 0x2e, G: 0x2e, B: 0x35, A: 0xff}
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

func (u *ui) mainView(gtx layout.Context) layout.Dimensions {
	job := u.c.Job()
	gap := layout.Spacer{Height: u.dp(10)}.Layout
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.label("Doom Bridge", u.th.Palette.Fg, 26)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.settings, "Settings", false, !job.Running)
				}))
		}),
		layout.Rigid(gap),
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
			cb := material.CheckBox(u.th, &u.delFiles, "Also delete downloaded files of maps no longer selected")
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
		return u.label(fmt.Sprintf("Done: %d synced, %d skipped", job.Synced, job.Skipped), green, 16)
	}
	return func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
}

func (u *ui) logView(gtx layout.Context, job ctl.Job) layout.Dimensions {
	if len(job.Log) == 0 {
		return layout.Dimensions{}
	}
	lines := job.Log
	if len(lines) > 6 {
		lines = lines[len(lines)-6:]
	}
	return layout.Inset{Top: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(lines))
		for i, l := range lines {
			l := l
			children[i] = layout.Rigid(u.label(l, muted, 13))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *ui) collectionList(gtx layout.Context, busy bool) layout.Dimensions {
	switch {
	case u.loading:
		return u.label("Loading collections…", muted, 16)(gtx)
	case u.colsErr != "":
		return u.label(u.colsErr, red, 16)(gtx)
	case len(u.cols) == 0:
		return u.label("No collections on the server yet.", muted, 16)(gtx)
	}
	if busy {
		gtx = gtx.Disabled()
	}
	return material.List(u.th, &u.colList).Layout(gtx, len(u.cols), func(gtx layout.Context, i int) layout.Dimensions {
		col := u.cols[i]
		b := u.checks[col.CollectionID]
		plural := "s"
		if len(col.PackageIDs) == 1 {
			plural = ""
		}
		return layout.Inset{Bottom: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			cb := material.CheckBox(u.th, b, fmt.Sprintf("%s  ·  %d map%s", col.Name, len(col.PackageIDs), plural))
			cb.TextSize = unit.Sp(19 * u.scale)
			cb.Size = u.dp(34)
			return layout.Inset{Top: u.dp(8), Bottom: u.dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
	rows := []layout.Widget{u.label("Settings", u.th.Palette.Fg, 26)}
	for _, f := range u.fields {
		f := f
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.editorRow(gtx, f.label, f.hint, &f.editor)
		})
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		label := "API token"
		if u.tokenSet {
			label += " (saved; leave blank to keep)"
		}
		return u.editorRow(gtx, label, "", &u.token)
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
	return material.List(u.th, &u.setList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: u.dp(12)}.Layout(gtx, rows[i])
	})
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
