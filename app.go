package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// docTab is one open document. dirtySig drives the tab dot and the window
// title so they update without rebuilding the editor.
type docTab struct {
	ID        int
	Path      string // "" until first save
	Title     string // display name (file base or placeholder)
	doc       *richtext.Document
	dirtySig  *ui.Signal[bool]
	savedText string // markdown as last read/saved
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

func (t *docTab) dirty() bool { return t.dirtySig != nil && t.dirtySig.Peek() }

func (t *docTab) setDirty(v bool) {
	if t.dirtySig == nil {
		t.dirtySig = ui.NewSignal(v)
		return
	}
	t.dirtySig.Set(v)
}

// app is the whole application state. Every piece of UI-mirrored state is
// a signal; plain fields here are only read inside untracked callbacks
// (event handlers), never to decide what the view shows.
type app struct {
	win *mygo.Window

	settings *settings

	// tabs
	tabs      []*docTab // plain; tabsSig mirrors it for the tab bar
	tabsSig   *ui.Signal[[]*docTab]
	activeID  *ui.Signal[int]
	nextTabID int

	// workspace / file pane
	rootSig   *ui.Signal[string]
	roots     []*fileNode // plain mirror of rootsSig for rescans
	rootsSig  *ui.Signal[[]*fileNode]
	expanded  *ui.Set[string]
	selPath   *ui.Signal[string]
	fileSig   *ui.Signal[int] // bumped when the tree must rescan
	filter    *ui.Signal[string]
	filesOpen *ui.Signal[bool]
	outOpen   *ui.Signal[bool]
	filesW    *ui.Signal[float32]
	outW      *ui.Signal[float32]

	// dialogs & popovers
	linkOpen *ui.Signal[bool]
	linkURL  *ui.Signal[string]
	topic    *ui.Signal[string]

	// find bar
	findOpen    *ui.Signal[bool]
	findQuery   *ui.Signal[string]
	replaceOpen *ui.Signal[bool]
	replaceText *ui.Signal[string]
}

func newApp() *app {
	st := loadSettings()
	a := &app{
		settings:    st,
		tabsSig:     ui.NewSignalFunc([]*docTab(nil), func(x, y []*docTab) bool { return false }),
		activeID:    ui.NewSignal(0),
		expanded:    ui.NewSet[string](),
		selPath:     ui.NewSignal(""),
		fileSig:     ui.NewSignal(0),
		filter:      ui.NewSignal(""),
		filesOpen:   ui.NewSignal(st.ShowFiles),
		outOpen:     ui.NewSignal(st.ShowOutline),
		filesW:      ui.NewSignal(st.FilesWidth),
		outW:        ui.NewSignal(st.OutlineWidth),
		rootSig:     ui.NewSignal(""),
		rootsSig:    ui.NewSignalFunc([]*fileNode(nil), func(x, y []*fileNode) bool { return false }),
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
			a.rootSig.Set(st.LastFolder)
			a.roots = scanChildren(st.LastFolder)
			a.expanded.Add(st.LastFolder)
			a.rootsSig.Set(a.roots)
		}
	}
	// Persist divider widths as the user drags them.
	ui.Watch(a.filesW.Get, func(v, _ float32) { a.settings.FilesWidth = v; a.settings.save() })
	ui.Watch(a.outW.Get, func(v, _ float32) { a.settings.OutlineWidth = v; a.settings.save() })

	a.newTab("", "")
	go func() {
		for range time.Tick(30 * time.Second) {
			a.autosave()
		}
	}()
	return a
}

func (a *app) autosave() {
	c := a.current()
	if c == nil || !c.dirty() || c.doc == nil {
		return
	}
	a.writeBackup(c.doc.Text().Markdown())
}

// --- tabs -------------------------------------------------------------------

func (a *app) syncTabs() { a.tabsSig.Set(a.tabs) }

func (a *app) newTab(path, title string) *docTab {
	a.nextTabID++
	t := &docTab{
		ID:       a.nextTabID,
		Path:     path,
		Title:    title,
		dirtySig: ui.NewSignal(false),
		doc: richtext.NewDocument(richtext.TextOf(richtext.Paragraph{
			Style: richtext.ParagraphStyle{Heading: 1},
		})),
	}
	a.tabs = append(a.tabs, t)
	a.syncTabs()
	a.activate(t)
	return t
}

func (a *app) activate(t *docTab) {
	if t == nil {
		return
	}
	a.activeID.Set(t.ID)
	if t.Path != "" {
		a.selPath.Set(t.Path)
	}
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
	if t := a.byID(a.activeID.Peek()); t != nil {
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
	if t.dirty() {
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
	wasActive := a.activeID.Peek() == t.ID
	for i, x := range a.tabs {
		if x == t {
			a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
			break
		}
	}
	a.syncTabs()
	if len(a.tabs) == 0 {
		a.newTab("", "")
	} else if wasActive {
		a.activate(a.tabs[0])
	}
	a.updateTitle()
}

// --- title & status ---------------------------------------------------------

func (a *app) updateTitle() {
	t := a.current()
	name := "MarkMyGo"
	if t != nil {
		name = t.name()
		if t.dirty() {
			name += " •"
		}
	}
	if a.win != nil {
		a.win.SetTitle(name + " — MarkMyGo")
	}
}

func (a *app) status(msg string) { a.topic.Set(msg) }

// confirmClose reports whether every tab may close. Called from OnClose.
func (a *app) confirmClose() bool {
	for _, t := range a.tabs {
		if !t.dirty() {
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
				if x.dirty() && !a.saveTabPathless(x) {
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

// --- styles -----------------------------------------------------------------

var (
	pageStyle = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	sidebarBg = s.Background(s.Palette.Surface)
	mutedS    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	secLabel  = s.Of(s.FontSize(11), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
)

// ghostBtn is a borderless, hover-tinting small button for toolbars and
// pane headers — the look Bear/iA use instead of boxed chrome buttons.
func ghostBtn(label, tip string, fn func()) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(tip).OnClick(fn).
		Style(s.Of(s.Padding(4, 8), s.Radius(6), s.MinWidth(28), s.NoShrink(true),
			s.Hover(s.Background(s.Palette.SurfaceHover))))
}

// --- layout -----------------------------------------------------------------

func (a *app) view() {
	// Shortcuts live only here; the native menu carries no accelerators
	// for these so a keypress can never fire twice.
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

	// Layout: Files | Outline | Editor, each outer pane a draggable
	// Split whose width persists. Simpler than nesting: one Split per
	// gap, shown only while its pane is open.
	ui.Row().Style(pageStyle).Children(func() {
		ui.Show(a.filesOpen, func() {
			ui.Split(a.filesW, func() { a.filePane() }, func() { a.centerColumn() }).
				Limits(ui.SplitLimits{FirstMin: 190, FirstMax: 420}).
				Reset(a.settings.FilesWidth)
		}, func() { a.centerColumn() })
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

// centerColumn is Outline | Editor, placed between Files and the editor.
func (a *app) centerColumn() {
	ui.Show(a.outOpen, func() {
		ui.Split(a.outW, func() { a.outlinePane() }, func() { a.editorPane() }).
			Limits(ui.SplitLimits{FirstMin: 160, FirstMax: 360}).
			Reset(a.settings.OutlineWidth)
	}, func() { a.editorPane() })
}

func (a *app) editorPane() {
	ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Background(s.Palette.Background))).Children(func() {
		// Tab bar, toolbar and editor rebuild together when the active
		// tab changes — and only then. Content edits flow through the
		// document's own signals, so the caret/IME survive typing.
		ui.Dynamic(func() {
			a.activeID.Get()
			a.tabsSig.Get()
			t := a.current()
			if t == nil {
				return
			}
			ui.Untrack(func() struct{} {
				a.tabBar()
				a.toolbarFor(t)
				a.editorFor(t)
				return struct{}{}
			})
		})
		a.statusBar()
	})
}

func (a *app) statusBar() {
	ui.Row().Style(s.Of(s.Padding(5, 12), s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Gap(12))).Children(func() {
		ui.Text(func() string {
			a.activeID.Get()
			t := a.current()
			if t == nil {
				return ""
			}
			txt := t.doc.Text().PlainText()
			words := len(strings.Fields(txt))
			runes := len([]rune(txt))
			path := t.Path
			if path == "" {
				path = "Untitled"
			}
			return fmt.Sprintf("%d words · %d chars · %s", words, runes, path)
		}).Style(s.Grow(1))
		ui.Text(a.topic).Style(mutedS)
		ui.Text(version).Style(mutedS)
	})
}

// --- file pane --------------------------------------------------------------

func (a *app) filePane() {
	ui.Column().Style(s.Of(sidebarBg, s.Gap(2), s.MinWidth(0))).Children(func() {
		// Header
		ui.Row().Style(s.Of(s.Padding(10, 12, 4, 12), s.Gap(4))).Children(func() {
			ui.Text("FILES").Style(secLabel, s.Grow(1))
			ghostBtn("+", "New file", func() { a.newFileInRoot() })
			ghostBtn("⤢", "Open folder…", func() { a.folderOpen() })
		})
		ui.SearchField(a.filter).Placeholder("Filter files…").Label("Filter files").
			Style(s.Of(s.Margin(4, 12), s.Width(s.Fill)))

		// Body: empty state or the tree. DynamicOn re-runs when the
		// folder changes — the bug that kept this pane blank before.
		ui.DynamicOn(func() string { return a.rootSig.Get() }, func(root string) {
			if root == "" {
				ui.Column().Style(s.Of(s.Padding(12), s.Gap(8))).Children(func() {
					ui.Text("No folder open. Open one to browse your notes as a tree.").Style(mutedS)
					ui.Button("Open folder…").OnClick(func() { a.folderOpen() })
					ui.Text("RECENT").Style(secLabel)
					ui.For(a.recentDirsMemo(), func(d string) string { return d }, func(d string) {
						ui.Button(filepath.Base(d)).Tooltip(d).Style(s.Width(s.Fill)).OnClick(func() { a.openFolder(d) })
					})
				})
				return
			}
			ui.Row().Style(s.Of(s.Padding(2, 12), s.Gap(4))).Children(func() {
				ui.Text(root).Style(s.Grow(1), mutedS)
				ghostBtn("×", "Close folder", func() { a.closeFolder() })
			})
			a.treeBody(root)
		})
	})
}

func (a *app) recentDirsMemo() *ui.Memo[[]string] {
	return ui.NewMemoFunc(func() []string {
		a.fileSig.Get()
		return a.settings.RecentDirs
	}, slices.Equal)
}

func (a *app) closeFolder() {
	a.rootSig.Set("")
	a.roots = nil
	a.rootsSig.Set(nil)
	a.settings.LastFolder = ""
	a.settings.save()
}

func (a *app) bumpFiles() {
	a.fileSig.Set(a.fileSig.Peek() + 1)
	// Rescan the visible tree.
	if root := a.rootSig.Peek(); root != "" {
		a.roots = scanChildren(root)
		// Re-attach kids for expanded folders.
		for _, n := range flattenTree(a.roots, a.expandedMap()) {
			if n.IsDir && a.expanded.Has(n.Path) {
				n.ensureKids()
			}
		}
		a.rootsSig.Set(a.roots)
	}
}

func (a *app) expandedMap() map[string]bool {
	m := map[string]bool{}
	for _, p := range a.expanded.PeekKeys() {
		m[p] = true
	}
	return m
}

func (a *app) treeBody(root string) {
	// Filtered: flat virtual list. Unfiltered: virtual tree.
	filter := a.filter.Get()
	if filter != "" {
		a.filteredList(root, filter)
		return
	}
	a.fileSig.Get()
	ui.Tree(a.rootsSig,
		func(n *fileNode) string { return n.Path },
		func(n *fileNode) []*fileNode { n.ensureKids(); return n.Kids },
		func(n *fileNode, r ui.TreeRow) {
			ui.Text(n.Name).Style(s.SingleLine(true))
		}).Expanded(a.expanded).Select(a.selPath).
		OnActivate(func(n *fileNode) {
			if !n.IsDir {
				a.openPath(n.Path)
			}
		}).
		RowLabel(func(n *fileNode) string { return n.Name }).
		RowHeight(26).
		Style(s.Of(s.Grow(1), s.MinHeight(0))).
		Label("Files")
}

func (a *app) filteredList(root, filter string) {
	f := strings.ToLower(filter)
	matches := func() []string {
		a.fileSig.Get()
		var out []string
		var walk func(dir string)
		walk = func(dir string) {
			for _, n := range scanChildren(dir) {
				if strings.Contains(strings.ToLower(n.Name), f) {
					out = append(out, n.Path)
				}
				if n.IsDir {
					walk(n.Path)
				}
			}
		}
		walk(root)
		return out
	}
	items := ui.NewMemoFunc(matches, slices.Equal)
	ui.List(items,
		func(p string) string { return p },
		func(p string, r ui.ListRow) {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				rel = p
			}
			ui.Text(rel).Style(s.SingleLine(true))
		}).Select(a.selPath).
		OnActivate(func(p string) { a.openPath(p) }).
		RowHeight(26).
		Style(s.Of(s.Grow(1), s.MinHeight(0))).
		Label("Filtered files")
}

// --- outline pane (between files and editor) --------------------------------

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
	ui.Column().Style(s.Of(sidebarBg, s.Gap(2), s.MinWidth(0))).Children(func() {
		ui.Text("OUTLINE").Style(secLabel, s.Padding(10, 12, 4, 12))
		ui.DynamicOn(func() int { return a.activeID.Get() }, func(_ int) {
			ui.Untrack(func() struct{} { a.outlineBody(); return struct{}{} })
		})
	})
}

func (a *app) outlineBody() {
	t := a.current()
	if t == nil {
		ui.Text("No document.").Style(s.Of(mutedS, s.Padding(4, 12)))
		return
	}
	hs := ui.NewMemoFunc(func() []heading {
		return headingsOf(ptrTo(t.doc.Text()))
	}, func(x, y []heading) bool { return slices.Equal(x, y) })
	// Empty-state binding: shown only while the memo is empty.
	ui.Show(func() bool { return len(hs.Get()) == 0 }, func() {
		ui.Text("No headings yet.\nType # followed by a space.").Style(s.Of(mutedS, s.Padding(4, 12)))
	})
	ui.List(hs,
		func(h heading) int { return h.Para },
		func(h heading, r ui.ListRow) {
			indent := float32(12 + (h.Level-1)*16)
			weight := s.FontWeight(600)
			if h.Level > 2 {
				weight = s.FontWeight(400)
			}
			ui.Text(h.Text).Style(s.Of(s.Padding(5, 8, 5, indent), s.SingleLine(true), weight)).OnClick(func() {
				t.doc.ScrollToParagraph(h.Para, s.Start)
			})
		}).RowHeight(28).Style(s.Of(s.Grow(1), s.MinHeight(0))).Label("Outline")
}

func ptrTo(t richtext.Text) *richtext.Text { return &t }
