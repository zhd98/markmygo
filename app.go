package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// docTab is one open document: the file (or "" for an untitled buffer) and
// the rich-text document the editor shows.
type docTab struct {
	ID        int
	Path      string // "" until first save
	Title     string // display name (file base or placeholder)
	doc       *richtext.Document
	dirty     bool
	savedText string // markdown as last read/saved, to detect changes
}

func (t *docTab) name() string {
	if t.Title != "" {
		return t.Title
	}
	if t.Path != "" {
		return filepath.Base(t.Path)
	}
	return "Untitled"
}

// app is the whole application state.
type app struct {
	win *mygo.Window

	settings *settings

	// tabs
	tabs      []*docTab
	activeID  int
	nextTabID int

	// workspace
	root      string // folder shown in the file pane, "" = none
	expanded  map[string]bool
	fileSig   *ui.Signal[int] // bump to rebuild the tree
	filter    *ui.Signal[string]
	filesOpen *ui.Signal[bool] // file pane visible
	outOpen   *ui.Signal[bool] // outline pane visible

	// current document signals (follow the active tab)
	version *ui.Signal[int] // bumped when the active tab changes/edits

	// dialogs & popovers
	linkOpen *ui.Signal[bool]
	linkURL  *ui.Signal[string]
	topic    *ui.Signal[string] // last status message

	// find bar
	findOpen    *ui.Signal[bool]
	findQuery   *ui.Signal[string]
	replaceOpen *ui.Signal[bool]
	replaceText *ui.Signal[string]

	// autosave timer state
	lastBackup time.Time
}

func newApp() *app {
	st := loadSettings()
	a := &app{
		settings:    st,
		expanded:    map[string]bool{},
		fileSig:     ui.NewSignal(0),
		filter:      ui.NewSignal(""),
		filesOpen:   ui.NewSignal(st.ShowFiles),
		outOpen:     ui.NewSignal(st.ShowOutline),
		version:     ui.NewSignal(0),
		linkOpen:    ui.NewSignal(false),
		linkURL:     ui.NewSignal(""),
		topic:       ui.NewSignal(""),
		findOpen:    ui.NewSignal(false),
		findQuery:   ui.NewSignal(""),
		replaceOpen: ui.NewSignal(false),
		replaceText: ui.NewSignal(""),
	}
	if st.LastFolder != "" {
		if info, err := os.Stat(st.LastFolder); err == nil && info.IsDir() {
			a.root = st.LastFolder
			a.expanded[st.LastFolder] = true
		}
	}
	a.newTab("", "")
	// Periodic autosave backup (best effort, cheap: runs only when dirty).
	go func() {
		for range time.Tick(30 * time.Second) {
			a.autosave()
		}
	}()
	return a
}

func (a *app) autosave() {
	c := a.current()
	if c == nil || !c.dirty || c.doc == nil {
		return
	}
	a.writeBackup(c.doc.Text().Markdown())
}

// --- tabs -------------------------------------------------------------------

func (a *app) newTab(path, title string) *docTab {
	a.nextTabID++
	t := &docTab{
		ID:    a.nextTabID,
		Path:  path,
		Title: title,
		doc: richtext.NewDocument(richtext.TextOf(richtext.Paragraph{
			Style: richtext.ParagraphStyle{Heading: 1},
		})),
	}
	a.tabs = append(a.tabs, t)
	a.activate(t)
	return t
}

func (a *app) activate(t *docTab) {
	a.activeID = t.ID
	a.version.Set(a.version.Peek() + 1)
	a.updateTitle()
}

func (a *app) byID(id int) *docTab {
	for _, t := range a.tabs {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (a *app) current() *docTab {
	if t := a.byID(a.activeID); t != nil {
		return t
	}
	if len(a.tabs) > 0 {
		return a.tabs[0]
	}
	return nil
}

// closeTab removes t after confirming unsaved changes.
func (a *app) closeTab(t *docTab) {
	if t == nil {
		return
	}
	if t.dirty {
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  a.win,
			Type:    mygo.MessageQuestion,
			Title:   "Close without saving?",
			Message: fmt.Sprintf("“%s” has unsaved changes.", t.name()),
			Buttons: []string{"Save", "Don't Save", "Cancel"},
		})
		switch res.Button {
		case 0:
			if !a.saveTab(t) {
				return
			}
		case 2:
			return
		}
	}
	for i, x := range a.tabs {
		if x == t {
			a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
			break
		}
	}
	if a.current() == nil {
		if len(a.tabs) > 0 {
			a.activate(a.tabs[0])
		} else {
			a.newTab("", "")
		}
	} else if t.ID == a.activeID {
		a.activate(a.current())
	}
	a.version.Set(a.version.Peek() + 1)
	a.updateTitle()
}

// --- title & status ---------------------------------------------------------

func (a *app) updateTitle() {
	t := a.current()
	name := "MarkMyGo"
	if t != nil {
		name = t.name()
		if t.dirty {
			name += " •"
		}
	}
	if a.win != nil {
		a.win.SetTitle(name + " — MarkMyGo")
	}
}

func (a *app) status(msg string) { a.topic.Set(msg) }

// confirmClose reports whether every tab may close. Called from OnClose;
// when it returns false the caller prevents the close.
func (a *app) confirmClose() bool {
	for _, t := range a.tabs {
		if !t.dirty {
			continue
		}
		res, _ := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  a.win,
			Type:    mygo.MessageQuestion,
			Title:   "Unsaved changes",
			Message: fmt.Sprintf("“%s” has unsaved changes. Save before quitting?", t.name()),
			Buttons: []string{"Save All", "Quit Anyway", "Cancel"},
		})
		switch res.Button {
		case 0:
			for _, x := range a.tabs {
				if x.dirty && !a.saveTabPathless(x) {
					return false
				}
			}
			return true
		case 1:
			return true
		default:
			return false
		}
	}
	return true
}

// --- layout -----------------------------------------------------------------

var (
	pageStyle = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	sideStyle = s.Of(s.NoShrink(true), s.Padding(10, 0), s.Gap(6), s.Background(s.Palette.Surface))
	mutedS    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	barS      = s.Of(s.Gap(4), s.Padding(6, 12), s.Background(s.Palette.Surface))
	statusS   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 12), s.Background(s.Palette.Surface))
)

func (a *app) view() {
	// Global shortcuts.
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.fileNew() })
	ui.Shortcut(ui.Cmd, ui.KeyO, func() { a.fileOpen() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, func() { a.folderOpen() })
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.saveCurrent() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { a.saveCurrentAs() })
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { a.closeCurrent() })
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { a.toggleFind(false) })
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyF, func() { a.toggleFind(true) })
	ui.Shortcut(ui.Cmd, ui.KeyP, func() { a.toggleFiles() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, func() { a.toggleOutline() })
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.openSettings() })

	ui.Row().Style(pageStyle).Children(func() {
		ui.Show(a.filesOpen.Get, func() { a.filePane() })
		a.editorPane()
		ui.Show(a.outOpen.Get, func() { a.outlinePane() })
	})
}

func (a *app) toggleFiles() {
	a.filesOpen.Set(!a.filesOpen.Peek())
	a.settings.ShowFiles = a.filesOpen.Peek()
	a.settings.save()
}

func (a *app) toggleOutline() {
	a.outOpen.Set(!a.outOpen.Peek())
	a.settings.ShowOutline = a.outOpen.Peek()
	a.settings.save()
}

func (a *app) editorPane() {
	ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
		a.tabBar()
		a.toolbar()
		// Rebuild only when the active tab (or font settings) change.
		// Content edits flow through the document's own signals, so the
		// editor widget and caret survive keystrokes.
		ui.Dynamic(func() {
			a.version.Get()
			t := a.current()
			if t == nil {
				return
			}
			ui.Untrack(func() struct{} { a.editorFor(t); return struct{}{} })
		})
		a.statusBar()
	})
}

func (a *app) statusBar() {
	ui.Row().Style(statusS).Children(func() {
		ui.Text(func() string {
			t := a.current()
			if t == nil {
				return ""
			}
			// Reading the document subscribes this text to its changes.
			txt := t.doc.Text().PlainText()
			words := len(strings.Fields(txt))
			runes := len([]rune(txt))
			path := t.Path
			if path == "" {
				path = "Untitled"
			}
			return fmt.Sprintf("%d words · %d chars · %s", words, runes, path)
		}).Style(s.Grow(1))
		ui.Text(func() string {
			a.topic.Get()
			return a.topic.Peek()
		}).Style(mutedS)
		ui.Text(version).Style(mutedS)
	})
}

// --- file pane --------------------------------------------------------------

func (a *app) filePane() {
	ui.Column().Style(s.Of(sideStyle, s.Width(250))).Children(func() {
		ui.Row().Style(s.Padding(0, 8)).Children(func() {
			ui.Text("Files").Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Button("+").Label("New file").Tooltip("New file").OnClick(func() { a.newFileInRoot() })
			ui.Button("▤").Label("Open folder").Tooltip("Open folder").OnClick(func() { a.folderOpen() })
		})
		ui.SearchField(a.filter).Placeholder("Filter files…").Label("Filter files").Style(s.Width(s.Fill))
		if a.root == "" {
			ui.Text("No folder open.").Style(mutedS)
			ui.Button("Open folder…").OnClick(func() { a.folderOpen() })
			ui.Text("Recent folders").Style(s.FontWeight(s.Bold))
			for _, d := range a.settings.RecentDirs {
				d := d
				ui.Button(filepath.Base(d)).Tooltip(d).OnClick(func() { a.openFolder(d) })
			}
			return
		}
		ui.Row().Style(s.Padding(0, 8)).Children(func() {
			ui.Text(a.root).Style(s.Grow(1), mutedS)
			ui.Button("×").Label("Close folder").Tooltip("Close folder").OnClick(func() {
				a.root = ""
				a.settings.LastFolder = ""
				a.settings.save()
				a.bumpFiles()
			})
		})
		a.fileTree()
	})
}

func (a *app) bumpFiles() { a.fileSig.Set(a.fileSig.Peek() + 1) }

func (a *app) fileTree() {
	a.fileSig.Get()
	filter := a.filter.Get()
	nodes := scanFolder(a.root, a.expanded, filter)
	if len(nodes) == 0 {
		ui.Text("No markdown files.").Style(mutedS)
		return
	}
	held := a.current()
	for _, n := range nodes {
		n := n
		indent := s.Padding(2+float32(n.Depth*14), 4)
		label := n.Name
		if n.IsDir {
			if n.Expanded {
				label = "▾ " + label
			} else {
				label = "▸ " + label
			}
		}
		isActive := !n.IsDir && held != nil && held.Path == n.Path
		st := s.Of(indent)
		if isActive {
			st = s.Of(indent, s.Background(s.Palette.Accent.Alpha(0.18)))
		}
		ui.Row().Style(st).Children(func() {
			ui.Text(label).Style(s.Grow(1)).OnClick(func() {
				if n.IsDir {
					a.expanded[n.Path] = !a.expanded[n.Path]
					a.bumpFiles()
				} else {
					a.openPath(n.Path)
				}
			})
			if !n.IsDir {
				ui.Button("…").Label("File actions").Tooltip("File actions").OnClick(func() { a.fileActions(n.Path) })
			} else {
				ui.Button("…").Label("Folder actions").Tooltip("Folder actions").OnClick(func() { a.folderActions(n.Path) })
			}
		})
	}
}

// --- outline pane -----------------------------------------------------------

type heading struct {
	Level int
	Text  string
	Para  int // paragraph index in the rich text
}

func headingsOf(t *richtext.Text) []heading {
	var out []heading
	if t == nil {
		return out
	}
	for i, p := range t.Paragraphs() {
		if p.Style.Heading > 0 && p.Style.Row == richtext.NoRow {
			var sb strings.Builder
			for _, r := range p.Runs {
				sb.WriteString(r.Text)
			}
			txt := strings.TrimSpace(sb.String())
			if txt == "" {
				continue
			}
			out = append(out, heading{Level: p.Style.Heading, Text: txt, Para: i})
		}
	}
	return out
}

func (a *app) outlinePane() {
	ui.Column().Style(s.Of(sideStyle, s.Width(220))).Children(func() {
		ui.Text("Outline").Style(s.FontWeight(s.Bold), s.Padding(0, 8))
		t := a.current()
		if t == nil {
			ui.Text("No document.").Style(mutedS)
			return
		}
		// Reading the document subscribes the pane to its changes; the
		// outline rebuilds when headings change.
		hs := headingsOf(ptrTo(t.doc.Text()))
		if len(hs) == 0 {
			ui.Text("No headings yet.\nUse # for a title.").Style(mutedS)
			return
		}
		for _, h := range hs {
			h := h
			indent := s.Padding(8+float32((h.Level-1)*14), 3)
			ui.Text(h.Text).Style(indent, s.Grow(1), s.FontWeight(s.Bold)).OnClick(func() {
				t.doc.ScrollToParagraph(h.Para, s.Start)
			})
		}
	})
}

func ptrTo(t richtext.Text) *richtext.Text { return &t }
