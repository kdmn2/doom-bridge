package gui

import (
	"image/color"

	"doom-bridge/internal/config"
)

// theme is the window's colour set for one game. Doom: blood red and
// hellfire orange on soot. Quake: rust and bronze on dark stone.
type theme struct {
	bg, fg, accent, accentFg, button, muted, heading, track, indicator color.NRGBA
}

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 0xff} }

var (
	doomTheme = theme{
		bg: rgb(0x1a, 0x0d, 0x0a), fg: rgb(0xf6, 0xe6, 0xdc), accent: rgb(0xb8, 0x22, 0x1a), accentFg: rgb(0xff, 0xff, 0xff),
		button: rgb(0x3b, 0x1a, 0x13), muted: rgb(0xc4, 0x9a, 0x8c), heading: rgb(0xff, 0x8a, 0x2a),
		track: color.NRGBA{R: 0xff, G: 0x8a, B: 0x2a, A: 0x22}, indicator: color.NRGBA{R: 0xff, G: 0xb0, B: 0x80, A: 0xa0},
	}
	quakeTheme = theme{
		bg: rgb(0x14, 0x13, 0x0d), fg: rgb(0xeb, 0xe2, 0xc8), accent: rgb(0x8a, 0x5a, 0x24), accentFg: rgb(0xff, 0xf4, 0xdc),
		button: rgb(0x2f, 0x2a, 0x1b), muted: rgb(0xad, 0xa3, 0x85), heading: rgb(0xd6, 0xac, 0x5c),
		track: color.NRGBA{R: 0xd6, G: 0xac, B: 0x5c, A: 0x22}, indicator: color.NRGBA{R: 0xe0, G: 0xcc, B: 0x9a, A: 0xa0},
	}
)

func themeFor(game string) theme {
	if game == config.GameQuake {
		return quakeTheme
	}
	return doomTheme
}

// applyTheme switches the colours to the current game. Called on the UI
// goroutine only (start-up and the mode switch).
func (u *ui) applyTheme() {
	t := themeFor(u.game)
	u.theme = t
	u.th.Palette.Bg, u.th.Palette.Fg = t.bg, t.fg
	u.th.Palette.ContrastBg, u.th.Palette.ContrastFg = t.accent, t.accentFg
	muted = t.muted
}
