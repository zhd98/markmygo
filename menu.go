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
func (a *app) setupMenu() {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{
			Label: "File",
			Submenu: []*mygo.MenuItem{
				{Label: "New", Accelerator: "CmdOrCtrl+N", Click: click(a.fileNew)},
				{Label: "Open…", Accelerator: "CmdOrCtrl+O", Click: click(a.fileOpen)},
				{Label: "Open Folder…", Accelerator: "CmdOrCtrl+Shift+O", Click: click(a.folderOpen)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Save", Accelerator: "CmdOrCtrl+S", Click: click(a.saveCurrent)},
				{Label: "Save As…", Accelerator: "CmdOrCtrl+Shift+S", Click: click(a.saveCurrentAs)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Export as HTML…", Click: click(a.exportHTML)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Close Tab", Accelerator: "CmdOrCtrl+W", Click: click(a.closeCurrent)},
			},
		},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleFormatMenu},
		{
			Label: "View",
			Submenu: []*mygo.MenuItem{
				{Label: "Files Pane", Accelerator: "CmdOrCtrl+P", Click: click(a.toggleFiles)},
				{Label: "Outline Pane", Accelerator: "CmdOrCtrl+Shift+L", Click: click(a.toggleOutline)},
				{Type: mygo.MenuItemSeparator},
				{Label: "Find", Accelerator: "CmdOrCtrl+F", Click: click(func() { a.toggleFind(false) })},
				{Label: "Find and Replace", Accelerator: "CmdOrCtrl+Alt+F", Click: click(func() { a.toggleFind(true) })},
				{Type: mygo.MenuItemSeparator},
				{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: click(a.openSettings)},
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
