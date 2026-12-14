package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// runDetached starts a program detached (for explorer/open/xdg-open).
func runDetached(name string, args ...string) {
	//nolint:gosec // args are app-controlled, paths come from the user
	cmd := exec.Command(name, args...)
	_ = cmd.Start()
}

// --- file actions -----------------------------------------------------------

func (a *app) fileNew() {
	t := a.newTab("", "")
	t.Title = uniqueName(a.effectiveFolder(), "Untitled")
	a.activate(t)
	a.status("New document")
}

func (a *app) effectiveFolder() string {
	if r := a.rootSig.Peek(); r != "" {
		return r
	}
	if a.settings.LastFolder != "" {
		return a.settings.LastFolder
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

func (a *app) fileOpen() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      a.win,
		Title:       "Open Markdown file",
		DefaultPath: a.effectiveFolder(),
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown", "txt", "mdown", "mkd"}},
			{Name: "All files", Extensions: []string{"*"}},
		},
		Multiple: true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	for _, p := range paths {
		a.openPath(p)
	}
}

func (a *app) folderOpen() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      a.win,
		Title:       "Open folder",
		DefaultPath: a.effectiveFolder(),
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	a.openFolder(paths[0])
}

func (a *app) openFolder(dir string) {
	a.rootSig.Set(dir)
	a.roots = scanChildren(dir)
	a.rootsSig.Set(a.roots)
	a.expanded.Clear()
	a.expanded.Add(dir)
	a.selPath.Set("")
	a.settings.LastFolder = dir
	a.rememberDir(dir)
	a.settings.save()
	a.status("Folder: " + dir)
	// Open the first markdown file so the editor is not empty.
	for _, n := range a.roots {
		if !n.IsDir {
			a.openPath(n.Path)
			break
		}
	}
}

func (a *app) rememberDir(dir string) {
	list := []string{dir}
	for _, d := range a.settings.RecentDirs {
		if d != dir {
			list = append(list, d)
		}
	}
	if len(list) > 8 {
		list = list[:8]
	}
	a.settings.RecentDirs = list
}

func (a *app) rememberFile(path string) {
	list := []string{path}
	for _, p := range a.settings.Recent {
		if p != path {
			list = append(list, p)
		}
	}
	if len(list) > 12 {
		list = list[:12]
	}
	a.settings.Recent = list
	a.settings.save()
}

// openPath opens (or activates) the tab for path. The tab is created
// with its content already parsed, so the editor, toolbar and outline
// all bind to the real document from the first frame.
func (a *app) openPath(path string) {
	for _, t := range a.tabs {
		if t.Path == path {
			a.activate(t)
			return
		}
	}
	content, err := readTextFile(path)
	if err != nil {
		mygo.Dialog.Error("Open failed", err.Error())
		return
	}
	a.nextTabID++
	t := &docTab{
		ID:        a.nextTabID,
		Path:      path,
		Title:     filepath.Base(path),
		dirtySig:  ui.NewSignal(false),
		savedText: content,
		doc:       richtext.NewDocument(richtext.ParseMarkdown(content)),
	}
	a.tabs = append(a.tabs, t)
	a.syncTabs()
	a.activate(t)
	a.bumpFiles()
	a.rememberFile(path)
	a.status("Opened " + filepath.Base(path))
}

// saveCurrent saves the active tab (asking for a path when untitled).
func (a *app) saveCurrent() {
	t := a.current()
	if t != nil {
		a.saveTab(t)
	}
}

// saveCurrentAs always asks for a destination.
func (a *app) saveCurrentAs() {
	t := a.current()
	if t == nil {
		return
	}
	a.saveTabAs(t)
}

// saveTab writes t to its path; returns false when cancelled or failed.
func (a *app) saveTab(t *docTab) bool {
	if t.Path == "" {
		return a.saveTabAs(t)
	}
	md := t.doc.Text().Markdown()
	if err := writeTextFile(t.Path, md); err != nil {
		mygo.Dialog.Error("Save failed", err.Error())
		return false
	}
	t.savedText = md
	t.setDirty(false)
	t.Title = filepath.Base(t.Path)
	a.updateTitle()
	a.bumpFiles()
	a.status("Saved " + t.Title)
	return true
}

// saveTabPathless is saveTab for documents without a path (quit flow).
func (a *app) saveTabPathless(t *docTab) bool { return a.saveTab(t) }

func (a *app) saveTabAs(t *docTab) bool {
	name := t.name()
	if t.Path != "" {
		name = filepath.Base(t.Path)
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.win,
		Title:       "Save Markdown file",
		DefaultPath: filepath.Join(a.effectiveFolder(), name),
		Filters: []mygo.FileFilter{
			{Name: "Markdown", Extensions: []string{"md", "markdown"}},
		},
	})
	if err != nil || path == "" {
		return false
	}
	old := t.Path
	t.Path = path
	if !a.saveTab(t) {
		t.Path = old
		return false
	}
	a.rememberFile(path)
	a.bumpFiles()
	return true
}

func (a *app) closeCurrent() {
	if t := a.current(); t != nil {
		a.closeTab(t)
	}
}

// --- new/rename/delete in the file pane -------------------------------------

func (a *app) newFileInRoot() {
	dir := a.rootSig.Peek()
	if dir == "" {
		dir = a.effectiveFolder()
	}
	a.newFileIn(dir)
}

func (a *app) newFileIn(dir string) {
	a.promptText("New file", "Name (e.g. notes.md):", uniqueName(dir, "Untitled"), func(name string) {
		if name == "" {
			return
		}
		p, err := createFile(dir, name)
		if err != nil {
			a.status("Could not create file: " + err.Error())
			return
		}
		a.bumpFiles()
		a.openPath(p)
	})
}

func (a *app) newFolderIn(parent string) {
	a.promptText("New folder", "Folder name:", "New Folder", func(name string) {
		if name == "" {
			return
		}
		p, err := createFolder(parent, name)
		if err != nil {
			a.status("Could not create folder: " + err.Error())
			return
		}
		a.expanded.Add(p)
		a.bumpFiles()
	})
}

func (a *app) renameInPane(path string) {
	_, base := filepath.Split(path)
	a.promptText("Rename", "New name:", base, func(name string) {
		if name == "" {
			return
		}
		a.doRename(path, name)
	})
}

func (a *app) doRename(path, name string) {
	newPath, err := renamePath(path, name)
	if err != nil {
		a.status("Could not rename: " + err.Error())
		return
	}
	// Retarget open tabs pointing at the old path (and children for dirs).
	prefix := path + string(filepath.Separator)
	for _, t := range a.tabs {
		if t.Path == path {
			t.Path = newPath
			t.Title = filepath.Base(newPath)
			a.updateTitle()
		} else if strings.HasPrefix(t.Path, prefix) {
			t.Path = newPath + t.Path[len(path):]
		}
	}
	a.syncTabs()
	a.bumpFiles()
	a.status("Renamed to " + filepath.Base(newPath))
}

func (a *app) deleteInPane(path string) {
	res, _ := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             a.win,
		Type:               mygo.MessageWarning,
		Title:              "Delete?",
		Message:            fmt.Sprintf("Delete %q permanently?", filepath.Base(path)),
		Buttons:            []string{"Delete", "Cancel"},
		DestructiveButtons: []int{0},
	})
	if res.Button != 0 {
		return
	}
	// Close tabs inside the deleted path.
	prefix := path + string(filepath.Separator)
	kept := a.tabs[:0]
	for _, t := range a.tabs {
		if t.Path == path || strings.HasPrefix(t.Path, prefix) {
			continue
		}
		kept = append(kept, t)
	}
	a.tabs = kept
	a.syncTabs()
	if err := deletePath(path); err != nil {
		a.status("Delete failed: " + err.Error())
		return
	}
	if len(a.tabs) == 0 {
		a.newTab("", "")
	} else {
		a.activate(a.current())
	}
	a.bumpFiles()
	a.status("Deleted " + filepath.Base(path))
}

// promptText asks for one line of text in a small modal window and runs
// onOK with the trimmed value when the user confirms.
func (a *app) promptText(title, label, initial string, onOK func(string)) {
	val := ui.NewSignal(initial)
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title: title,
		Width: 400, Height: 180,
		Parent: a.win, Modal: true,
		Content: ui.View(func() {
			ui.Column().Style(s.Of(s.Padding(16), s.Gap(10))).Children(func() {
				ui.Text(label).Style(s.FontWeight(s.Bold))
				ui.TextInput(val).Placeholder(initial).OnSubmit(func() {
					onOK(strings.TrimSpace(val.Peek()))
					win.Destroy()
				}).Label(label).Style(s.Width(s.Fill)).Focus()
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton("OK").OnClick(func() {
						onOK(strings.TrimSpace(val.Peek()))
						win.Destroy()
					})
					ui.Button("Cancel").OnClick(func() { win.Destroy() })
				})
			})
		}),
	})
}

// fileActions offers rename / reveal / delete for a file via a small
// chooser window.
func (a *app) fileActions(path string) {
	a.chooseAction(path, false)
}

func (a *app) folderActions(path string) {
	a.chooseAction(path, true)
}

func (a *app) chooseAction(path string, isDir bool) {
	var win *mygo.Window
	row := func(label string, fn func()) {
		ui.Button(label).Style(s.Width(s.Fill)).OnClick(func() {
			win.Destroy()
			fn()
		})
	}
	win = mygo.NewWindow(mygo.WindowOptions{
		Title: filepath.Base(path),
		Width: 300, Height: 260,
		Parent: a.win, Modal: true,
		Content: ui.View(func() {
			ui.Column().Style(s.Of(s.Padding(14), s.Gap(8))).Children(func() {
				if isDir {
					row("New file here…", func() { a.newFileIn(path) })
					row("New folder here…", func() { a.newFolderIn(path) })
				} else {
					row("Open", func() { a.openPath(path) })
				}
				row("Rename…", func() { a.renameInPane(path) })
				row("Reveal in file manager", func() { revealInFileManager(path) })
				row("Delete…", func() { a.deleteInPane(path) })
				row("Cancel", func() {})
			})
		}),
	})
}
