package gui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"doom-bridge/internal/config"
	"doom-bridge/internal/ctl"
)

// quakeUI is the state of Quake mode's own screens: its settings and the Play list.
type quakeUI struct {
	baseDir    widget.Editor
	baseChoice widget.Enum // key: a found base folder
	baseDirs   []string
	portChoice widget.Enum // key: port label, "" = automatic
	args       widget.Editor
	addPath    widget.Editor
	scanBtn    widget.Clickable
	addBtn     widget.Clickable
	saveBtn    widget.Clickable
	backBtn    widget.Clickable
	setList    widget.List
	status     string

	mods     []ctl.QuakeMod
	playBtns []widget.Clickable
	plainBtn widget.Clickable // couch-quake, or the port without a mod
	plainTo  string           // what plainBtn starts, "" if nothing can
	playList widget.List
	playMsg  string
}

func (u *ui) quake() bool { return u.game == config.GameQuake }

// switchGame changes between Doom and Quake mode.
func (u *ui) switchGame(game string) {
	if game == u.game || u.c.Job().Running {
		return
	}
	if err := u.c.SetGame(game); err != nil {
		u.msg = "Could not switch: " + err.Error()
		return
	}
	u.game = game
	u.applyTheme()
	u.msg = ""
	u.cols, u.checks = nil, map[string]*widget.Bool{}
	u.reload()
}

// modeSwitch draws the Doom / Quake buttons of the header.
func (u *ui) modeSwitch(gtx layout.Context, busy bool) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &u.doomBtn, "Doom", !u.quake(), !busy)
		}),
		layout.Rigid(layout.Spacer{Width: u.dp(4)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &u.quakeBtn, "Quake", u.quake(), !busy)
		}),
	)
}

func (u *ui) loadQuakeSettings() {
	q := &u.q
	cfg := u.c.Config()
	q.baseDir.SingleLine, q.args.SingleLine, q.addPath.SingleLine = true, true, true
	q.baseDir.SetText(cfg.Quake.BaseDir)
	q.args.SetText(cfg.Quake.Args)
	q.baseDirs = u.c.QuakeBaseDirs()
	q.baseChoice.Value = cfg.Quake.BaseDir
	q.portChoice.Value = cfg.Quake.Port
	q.status = ""
}

func (u *ui) saveQuakeSettings() error {
	q := &u.q
	if err := u.saveSettings(); err != nil { // server URL, token and download folder are shared
		return err
	}
	base, args, port := strings.TrimSpace(q.baseDir.Text()), strings.TrimSpace(q.args.Text()), q.portChoice.Value
	return u.c.Update(func(c *config.Config) {
		c.Quake.BaseDir, c.Quake.Args, c.Quake.Port = base, args, port
	})
}

func (u *ui) loadQuakeMods() {
	u.q.mods = u.c.QuakeMods()
	u.q.playBtns = make([]widget.Clickable, len(u.q.mods))
	u.q.playMsg = ""
	u.q.plainTo, _ = u.c.CheckQuakePlay("")
}

// playQuake runs the same flow as "doom-bridge --game quake play --mod <id>": sync saves, play,
// sync saves, then this window comes back (see handOver). mod "" starts couch-quake or plain Quake.
func (u *ui) playQuake(mod string) {
	if _, err := u.c.CheckQuakePlay(mod); err != nil {
		u.q.playMsg = "Could not start: " + err.Error()
		return
	}
	args := []string{"play", "--game", "quake"}
	if mod != "" {
		args = append(args, "--mod", mod)
	}
	if err := handOver(args); err != nil {
		u.q.playMsg = "Could not start: " + err.Error()
	}
}

// handleQuake reacts to the Quake screens' buttons.
func (u *ui) handleQuake(gtx layout.Context) {
	q := &u.q
	for u.doomBtn.Clicked(gtx) {
		u.switchGame(config.GameDoom)
	}
	for u.quakeBtn.Clicked(gtx) {
		u.switchGame(config.GameQuake)
	}
	for u.playNav.Clicked(gtx) {
		u.loadQuakeMods()
		u.screen = screenQuakePlay
	}
	if u.screen == screenQuakePlay {
		for i := range q.playBtns {
			for q.playBtns[i].Clicked(gtx) {
				u.playQuake(q.mods[i].PackageID)
			}
		}
		for q.plainBtn.Clicked(gtx) {
			u.playQuake("")
		}
		for q.backBtn.Clicked(gtx) {
			u.screen = screenMain
		}
	}
	if u.screen != screenQuakeSettings {
		return
	}
	if q.baseChoice.Update(gtx) {
		q.baseDir.SetText(q.baseChoice.Value)
	}
	for q.scanBtn.Clicked(gtx) {
		added, err := u.c.ScanQuakePorts()
		switch {
		case err != nil:
			q.status = "Scan failed: " + err.Error()
		case len(added) == 0:
			q.status = "No new Quake ports found."
		default:
			q.status = "Added: " + strings.Join(added, ", ")
		}
		q.baseDirs = u.c.QuakeBaseDirs()
	}
	for q.addBtn.Clicked(gtx) {
		if err := u.c.AddQuakePort(q.addPath.Text()); err != nil {
			q.status = "Could not add: " + err.Error()
		} else {
			q.status = "Added."
			q.addPath.SetText("")
		}
	}
	for q.saveBtn.Clicked(gtx) {
		if err := u.saveQuakeSettings(); err != nil {
			q.status = "Could not save: " + err.Error()
		} else {
			q.status = "Saved"
		}
	}
	for q.backBtn.Clicked(gtx) {
		u.screen = screenMain
		u.reload()
	}
}

func (u *ui) radio(e *widget.Enum, key, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		r := material.RadioButton(u.th, e, key, text)
		r.TextSize = unit.Sp(17 * u.scale)
		r.Size = u.dp(28)
		return layout.Inset{Top: u.dp(4), Bottom: u.dp(4)}.Layout(gtx, r.Layout)
	}
}

func (u *ui) quakeSettingsView(gtx layout.Context) layout.Dimensions {
	q := &u.q
	cfg := u.c.Config()
	rows := []layout.Widget{
		u.label("Quake settings", u.theme.heading, 26),
		u.label("Server, token and download folder are shared with Doom mode.", muted, 14),
		u.editor(u.fields[0].label, u.fields[0].hint, &u.fields[0].editor),
		func(gtx layout.Context) layout.Dimensions {
			label := "API token"
			if u.tokenSet {
				label += " (saved; leave blank to keep)"
			}
			return u.editorRow(gtx, label, "", &u.token)
		},
		u.editor(u.fields[3].label, "", &u.fields[3].editor),
	}
	base := []layout.Widget{u.label("Quake base folder: the folder with id1/pak0.pak. Mods are installed beside id1, one folder each.", muted, 14)}
	for _, d := range q.baseDirs {
		base = append(base, u.radio(&q.baseChoice, d, d))
	}
	if len(q.baseDirs) == 0 {
		base = append(base, u.label("None found in ~/.ironwail, ~/.quakespasm, ~/.vkquake, Flatpak data, Steam or GOG folders.", red, 14))
	}
	base = append(base, u.editor("Or type its path", "/home/deck/.ironwail", &q.baseDir))
	rows = append(rows, u.card(u.stack(base...)))

	ports := []layout.Widget{u.label("Quake source port used by Play", muted, 14)}
	auto := "Automatic (first usable one)"
	if p := cfg.QuakePort(); p != nil && cfg.Quake.Port == "" {
		auto += ": " + p.Label()
	}
	ports = append(ports, u.radio(&q.portChoice, "", auto))
	for _, p := range cfg.Quake.Ports {
		text := p.Label()
		if prob := p.Problem(); prob != "" {
			text += "  (not usable: " + prob + ")"
		} else if p.Path != "" {
			text += "  ·  " + p.Path
		}
		ports = append(ports, u.radio(&q.portChoice, p.Label(), text))
	}
	ports = append(ports,
		func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &q.scanBtn, "Find Quake ports on this device", false, true)
		},
		u.label("Looks for Ironwail, Quakespasm, Quakespasm-Spiked, vkQuake, FTEQW and DarkPlaces in ~/Apps, ~/Games, ~/.local/bin and PATH (programs and AppImages), and for their Flatpaks.", muted, 13),
		u.editor("Add a program by path", "/home/deck/Apps/ironwail/ironwail", &q.addPath),
		func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &q.addBtn, "Add program", false, true)
		},
		u.editor("Extra arguments for every Quake launch", "+skill 2", &q.args),
	)
	rows = append(rows, u.card(u.stack(ports...)))
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &q.saveBtn, "Save", true, true) }),
			layout.Rigid(layout.Spacer{Width: u.dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &q.backBtn, "Back", false, true) }),
			layout.Rigid(layout.Spacer{Width: u.dp(14)}.Layout),
			layout.Flexed(1, u.label(q.status, muted, 15)),
		)
	})
	q.setList.Axis = layout.Vertical
	return u.list(&q.setList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: u.dp(12)}.Layout(gtx, rows[i])
	})
}

func (u *ui) quakePlayView(gtx layout.Context) layout.Dimensions {
	q := &u.q
	cfg := u.c.Config()
	portText := "No Quake port found: add one in Settings."
	if p := cfg.QuakePort(); p != nil {
		portText = "Mods start with " + p.Label() + ". Saves are synced before and after; close the game to come back here."
	}
	rows := []layout.Widget{
		u.label("Play Quake", u.theme.heading, 26),
		u.label(portText, muted, 14),
	}
	if q.plainTo != "" {
		text := "Open " + q.plainTo
		if q.plainTo != "couch-quake" {
			text = "Plain Quake with " + q.plainTo
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &q.plainBtn, text, false, true)
		})
	}
	for i, m := range q.mods {
		i, m := i, m
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			sub := m.Gamedir
			if m.BaseGame != "" && m.BaseGame != "quake" {
				sub += "  ·  needs " + m.BaseGame
			}
			if m.StartMap != "" {
				sub += "  ·  starts at " + m.StartMap
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.stack(u.label(m.Title, u.th.Palette.Fg, 19), u.label(sub, muted, 14))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &q.playBtns[i], "Play", true, cfg.QuakePort() != nil)
				}),
			)
		})
	}
	if len(q.mods) == 0 {
		rows = append(rows, u.label("No Quake mods installed yet. Pick collections and press Download / Sync.", muted, 15))
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &q.backBtn, "Back", false, true) }),
			layout.Rigid(layout.Spacer{Width: u.dp(14)}.Layout),
			layout.Flexed(1, u.label(q.playMsg, muted, 15)),
		)
	})
	q.playList.Axis = layout.Vertical
	return u.list(&q.playList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: u.dp(12)}.Layout(gtx, rows[i])
	})
}
