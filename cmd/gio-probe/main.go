// Command gio-probe is a throwaway window used to check that a Gio binary built here
// opens and takes touch/mouse input on the Steam Deck in Game Mode.
package main

import (
	"fmt"
	"os"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("gio-probe"))
		th := material.NewTheme()
		var btn widget.Clickable
		var ops op.Ops
		n := 0
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				os.Exit(0)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				if btn.Clicked(gtx) {
					n++
				}
				layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return material.Button(th, &btn, fmt.Sprintf("Tap me: %d", n)).Layout(gtx)
				})
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}
