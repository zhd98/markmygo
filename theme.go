package main

import (
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// openSettings shows the settings window (appearance, fonts, panes).
func (a *app) openSettings() {
	theme := ui.NewSignal(a.settings.Theme)
	font := ui.NewSignal(a.settings.FontFamily)
	size := ui.NewSignal(strconv.Itoa(int(a.settings.FontSize)))
	height := ui.NewSignal(strconv.FormatFloat(float64(a.settings.LineHeight), 'f', 2, 32))
	wrap := ui.NewSignal(a.settings.WordWrap)

	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title: "MarkMyGo Settings",
		Width: 440, Height: 430,
		Parent: a.win, Modal: true,
		Content: ui.View(func() {
			ui.Column().Style(s.Of(s.Padding(18), s.Gap(14), s.Width(s.Fill))).Children(func() {
				ui.Text("Appearance").Style(s.FontWeight(s.Bold), s.FontSize(16))
				ui.Select(theme, []string{"system", "light", "dark"}).Label("Theme").Style(s.Width(200))
				ui.Text("“system” follows the OS light/dark setting automatically.").Style(mutedS)

				ui.Text("Editor").Style(s.FontWeight(s.Bold), s.FontSize(16))
				ui.TextInput(font).Placeholder("Font family (blank = default)").Label("Font family").Style(s.Width(s.Fill))
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.TextInput(size).Placeholder("16").Label("Font size").Style(s.Width(90))
					ui.TextInput(height).Placeholder("1.6").Label("Line height").Style(s.Width(90))
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Checkbox(wrap, "Wrap long lines (saved for future use)")
				})
				ui.Text("Changes apply to the current document immediately; reopen a note to refresh all tabs.").Style(mutedS)

				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton("Save").OnClick(func() {
						a.settings.Theme = theme.Peek()
						a.settings.FontFamily = font.Peek()
						if v, err := strconv.Atoi(size.Peek()); err == nil && v >= 10 && v <= 32 {
							a.settings.FontSize = float32(v)
						}
						if v, err := strconv.ParseFloat(height.Peek(), 32); err == nil && v >= 1 && v <= 2.5 {
							a.settings.LineHeight = float32(v)
						}
						a.settings.WordWrap = wrap.Peek()
						a.settings.save()
						mygo.Theme.SetSource(a.settings.themeSource())
						a.version.Set(a.version.Peek() + 1)
						a.status("Settings saved")
						win.Destroy()
					})
					ui.Button("Cancel").OnClick(func() { win.Destroy() })
				})
			})
		}),
	})
	_ = win
}
