package main

import (
	"github.com/egoist/mygo"
)

// click wraps a no-arg action into a menu item's Click signature.
func click(fn func()) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) { fn() }
}

// setupMenu installs the application menu. Role items route to the focused
// rich-text editor automatically (undo/redo/cut/copy/paste, Format menu).
// No Accelerators here: every shortcut is registered once in view() via
// ui.Shortcut, so a keypress can never fire twice (which would make
// toggles look dead).
func (a *app) setupMenu() {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{
			Label: "File",
			Submenu: []*mygo.MenuItem{
				{Label: "New", Click: click(a.fileNew)},
				{Label: "Open…", Click: click(a.fileOpen)},
				{Label: "Open Folder…", Click: click(a.folderOpen)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Save", Click: click(a.saveCurrent)},
				{Label: "Save As…", Click: click(a.saveCurrentAs)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Export as HTML…", Click: click(a.exportHTML)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Close Tab", Click: click(a.closeCurrent)},
			},
		},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleFormatMenu},
		{
			Label: "View",
			Submenu: []*mygo.MenuItem{
				{Label: "Files Pane", Click: click(a.toggleFiles)},
				{Label: "Outline Pane", Click: click(a.toggleOutline)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Find", Click: click(func() { a.toggleFind(false) })},
				{Label: "Find and Replace", Click: click(func() { a.toggleFind(true) })},
				{Type: mygo.MenuItemSeparator},
				{Label: "Settings…", Click: click(a.openSettings)},
				{Label: "About MarkMyGo", Click: click(a.about)},
			},
		},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (a *app) about() {
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  a.win,
		Type:    mygo.MessageInfo,
		Title:   "About MarkMyGo",
		Message: "MarkMyGo " + version,
		Detail:  "A native Markdown editor built with MyGo (pure Go, no webview).\nWYSIWYG editing via ui/richtext; CommonMark + GitHub extensions.\nPortable builds keep all data next to the executable.",
	})
}
