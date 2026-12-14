// Command markmygo is a native Markdown editor built on MyGo's own UI
// toolkit (package ui/richtext) — no webview anywhere. The window is
// three panes: files, outline, and a WYSIWYG editor.
//
//	go run .
//
// MarkMyGo keeps everything it writes (settings, recent files, backups)
// inside a data directory next to the executable by default, so the
// portable builds never touch system locations.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// version is the app version, set at build time by the release workflow
// (-ldflags "-X main.version=vX.Y.Z"); "dev" when built plainly.
var version = "dev"

func main() {
	a := newApp()

	// Settings made before Run apply once the loop starts.
	mygo.Theme.SetSource(a.settings.themeSource())

	mygo.App.WhenReady(func() {
		a.setupMenu()
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:    "MarkMyGo",
			Width:    1280,
			Height:   820,
			MinWidth: 720, MinHeight: 480,
			StateKey: "main",
			Content:  ui.View(a.view),
		})
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.confirmClose() {
				return
			}
			e.PreventDefault()
		})
		a.updateTitle()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
