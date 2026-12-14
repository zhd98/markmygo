package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// bearTheme is the editor's look: generous paragraph spacing, swelling
// headings, roomy code blocks. Zero fields inherit richtext.DefaultTheme.
var bearTheme = &richtext.Theme{
	ParagraphSpacing: 0.55,
	Indent:           1.9,
	Headings: [6]richtext.HeadingStyle{
		{Size: 1.75, Weight: 700, Top: 1.15, Bottom: 0.45},
		{Size: 1.35, Weight: 650, Top: 1.05, Bottom: 0.4},
		{Size: 1.15, Weight: 700, Top: 0.95, Bottom: 0.35},
		{Size: 1.05, Weight: 700, Top: 0.85, Bottom: 0.3},
		{Size: 1.0, Weight: 700, Top: 0.8, Bottom: 0.3},
		{Size: 0.95, Weight: 700, Top: 0.75, Bottom: 0.3},
	},
	CodeBlockPadding: [2]float32{0.9, 0.6},
	CodeBlockRadius:  0.35,
	TableSpacing:     0.8,
	TableCellPadding: [2]float32{0.7, 0.45},
}

// --- editor -----------------------------------------------------------------

func (a *app) editorFor(t *docTab) {
	doc := t.doc
	opts := richtext.EditorOptions{
		Label:       "Markdown document",
		Placeholder: "Start writing…",
		Font:        a.settings.FontFamily,
		FontSize:    a.settings.FontSize,
		LineHeight:  a.settings.LineHeight,
		Theme:       bearTheme,
		OnChange: func() {
			t.setDirty(true)
			a.updateTitle()
		},
		OnLinkCommand: func() { a.openLink(doc) },
	}
	// The page: borderless EditorBase on the window canvas with a wide,
	// calm inset — the Bear/iA one-column sheet.
	ui.Column().Style(s.Of(
		s.Grow(1), s.MinHeight(0),
		s.Padding(28, 56, 40, 56),
		s.Background(s.Palette.Background),
	)).Children(func() {
		richtext.EditorBase(doc, opts).Style(s.Grow(1), s.MinHeight(0))
	})
	ui.Show(a.findOpen, func() { a.findBar(doc) })
}

// --- tab bar ----------------------------------------------------------------

func (a *app) tabBar() {
	ui.Row().Style(s.Of(
		s.Padding(6, 12), s.Gap(2),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		ui.For(a.tabsSig, func(t *docTab) int { return t.ID }, func(t *docTab) {
			isActive := t.ID == a.activeID.Peek()
			st := s.Of(s.Padding(5, 10), s.NoShrink(true), s.Radius(6))
			if isActive {
				st = s.Of(st, s.Background(s.Palette.Background))
			}
			ui.Row().Style(st).Children(func() {
				ui.Text(func() string {
					name := t.name()
					if t.dirtySig.Get() {
						name += " •"
					}
					return name
				}).Style(s.SingleLine(true)).OnClick(func() { a.activate(t) })
				ghostBtn("×", "Close "+t.name(), func() { a.closeTab(t) })
			})
		})
		ghostBtn("+", "New document", func() { a.fileNew() })
	})
}

// --- toolbar ----------------------------------------------------------------

func (a *app) toolbarFor(t *docTab) {
	doc := t.doc
	f := ui.NewMemoFunc(doc.Formatting, func(x, y richtext.Formatting) bool { return x == y })
	tool := s.Of(s.Padding(4, 8), s.MinWidth(28), s.NoShrink(true), s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	toolOn := s.Background(s.Palette.Accent.Alpha(0.16))
	btn := func(label, tip string, on func(richtext.Formatting) bool, run func(), look s.Attr) ui.Element {
		return ui.ButtonBase().Label(label).Tooltip(tip).OnClick(run).Style(s.Dynamic(func() s.Attr {
			st := s.Of(tool, look)
			if on != nil && on(f.Get()) {
				st = s.Of(st, toolOn)
			}
			return st
		}))
	}
	divider := s.Of(s.Width(1), s.Height(18), s.Background(s.Palette.Border), s.NoShrink(true))

	ui.Row().Style(s.Of(
		s.Padding(6, 12), s.Gap(2),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		names := map[int]string{0: "Body", 1: "Title", 2: "Heading", 3: "Subheading"}
		levels := map[string]int{"Body": 0, "Title": 1, "Heading": 2, "Subheading": 3}
		styleSig := ui.NewSignal("")
		ui.Watch(func() string {
			fm := f.Get()
			if fm.ParagraphsMixed {
				return ""
			}
			return names[fm.Paragraph.Heading]
		}, func(sv, _ string) { styleSig.Set(sv) })
		ui.Watch(styleSig.Get, func(sv, _ string) {
			if lv, ok := levels[sv]; ok && f.Peek().Paragraph.Heading != lv {
				doc.SetHeading(lv)
			}
		})
		ui.Select(styleSig, []string{"Title", "Heading", "Subheading", "Body"}).
			Style(s.Width(118), s.NoShrink(true)).Label("Paragraph style")

		ui.Box().Style(divider)
		btn("B", "Bold", func(fm richtext.Formatting) bool { return fm.Bold == richtext.FormatOn }, doc.ToggleBold, s.FontWeight(s.Bold))
		btn("I", "Italic", func(fm richtext.Formatting) bool { return fm.Italic == richtext.FormatOn }, doc.ToggleItalic, s.Italic(true))
		btn("U", "Underline", func(fm richtext.Formatting) bool { return fm.Underline == richtext.FormatOn }, doc.ToggleUnderline, s.Underline(true))
		btn("S", "Strikethrough", func(fm richtext.Formatting) bool { return fm.Strikethrough == richtext.FormatOn }, doc.ToggleStrikethrough, s.Strikethrough(true))
		btn("`", "Inline code", func(fm richtext.Formatting) bool { return fm.Code == richtext.FormatOn }, doc.ToggleCode, s.Attr{})

		linkBtn := btn("Link", "Link (⌘K)", func(fm richtext.Formatting) bool { return fm.Link != "" }, func() { a.openLink(doc) }, s.Attr{})
		ui.Popover(linkBtn, a.linkOpen, func(panel ui.Element) {
			ui.Row().Style(s.Gap(6)).Children(func() {
				set := func() {
					doc.SetLink(strings.TrimSpace(a.linkURL.Peek()))
					a.linkOpen.Set(false)
				}
				ui.TextInput(a.linkURL).Placeholder("https://").OnSubmit(set).Label("URL").Style(s.Width(260)).Focus()
				ui.PrimaryButton("Link").OnClick(set)
				ui.Show(func() bool { return f.Get().Link != "" }, func() {
					ui.Button("Remove").OnClick(func() {
						doc.SetLink("")
						a.linkOpen.Set(false)
					})
				})
			})
		})

		ui.Box().Style(divider)
		list := func(kind richtext.ListKind) func(richtext.Formatting) bool {
			return func(fm richtext.Formatting) bool { return fm.Paragraph.List == kind }
		}
		btn("•", "Bulleted list", list(richtext.Bullets), func() { doc.ToggleList(richtext.Bullets) }, s.Attr{})
		btn("1.", "Numbered list", list(richtext.Numbers), func() { doc.ToggleList(richtext.Numbers) }, s.Attr{})
		btn("☑", "Task list", list(richtext.Tasks), func() { doc.ToggleList(richtext.Tasks) }, s.Attr{})
		btn("❝", "Quote", func(fm richtext.Formatting) bool { return fm.Paragraph.Quote }, doc.ToggleQuote, s.Attr{})
		btn("{}", "Code block", func(fm richtext.Formatting) bool { return fm.Paragraph.CodeBlock }, doc.ToggleCodeBlock, s.Attr{})

		ui.Box().Style(divider)
		btn("Table", "Insert table", nil, func() { a.insertTable(doc) }, s.Attr{})
		btn("Image", "Insert image…", nil, func() { a.insertImage(doc) }, s.Attr{})
		btn("A−", "Smaller text", nil, func() { a.adjustFont(-1) }, s.Attr{})
		btn("A+", "Larger text", nil, func() { a.adjustFont(1) }, s.Attr{})
	})
}

// openLink prepares the link popover for doc's selection.
func (a *app) openLink(doc *richtext.Document) {
	a.linkURL.Set(doc.Formatting().Link)
	a.linkOpen.Set(true)
}

// insertTable inserts a small starter table at the caret.
func (a *app) insertTable(doc *richtext.Document) {
	tbl := richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{Row: richtext.HeaderRow, Columns: "---"}, Runs: []richtext.Run{{Text: "Column\ttab-separated"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Row: richtext.BodyRow, Columns: "---"}},
	)
	doc.Insert(tbl)
}

// insertImage asks for an image file and inserts it as an attachment.
func (a *app) insertImage(doc *richtext.Document) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win,
		Title:  "Insert image",
		Filters: []mygo.FileFilter{
			{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "gif", "svg", "webp", "bmp"}},
		},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	path := paths[0]
	data, err := os.ReadFile(path)
	if err != nil {
		a.status("Could not read image: " + err.Error())
		return
	}
	img, err := ui.DecodeBitmapScaled(data, 640)
	if err != nil {
		a.status("Not a supported image: " + err.Error())
		return
	}
	att := &richtext.Attachment{Name: filepath.Base(path), Image: img}
	doc.Insert(richtext.TextOf(richtext.Paragraph{Runs: []richtext.Run{
		{Text: string(richtext.ObjectReplacement), Attributes: richtext.Attributes{Attachment: att}},
	}}))
	a.status("Inserted " + filepath.Base(path))
}

// adjustFont changes the editor font size by delta steps (clamped). The
// editor rebuilds because FontSize is an EditorOptions value.
func (a *app) adjustFont(delta int) {
	a.settings.FontSize += float32(delta)
	if a.settings.FontSize < 10 {
		a.settings.FontSize = 10
	}
	if a.settings.FontSize > 32 {
		a.settings.FontSize = 32
	}
	a.settings.save()
	a.bumpEditor()
	a.status("Font size " + strconv.Itoa(int(a.settings.FontSize)))
}

// bumpEditor forces the editor pane's Dynamic to rebuild (font settings).
func (a *app) bumpEditor() { a.activeID.Set(a.activeID.Peek()) }

// --- find & replace ---------------------------------------------------------

func (a *app) toggleFind(withReplace bool) {
	if withReplace {
		a.replaceOpen.Set(!a.replaceOpen.Peek())
		if a.replaceOpen.Peek() {
			a.findOpen.Set(true)
		}
	} else {
		a.findOpen.Set(!a.findOpen.Peek())
	}
}

func (a *app) findBar(doc *richtext.Document) {
	ui.Row().Style(s.Of(
		s.Padding(6, 12), s.Gap(6),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)).Children(func() {
		ui.SearchField(a.findQuery).Placeholder("Find…").OnSubmit(func() { a.findNext(doc, false) }).Label("Find").Style(s.Width(220))
		ghostBtn("↓", "Find next", func() { a.findNext(doc, false) })
		ghostBtn("↑", "Find previous", func() { a.findNext(doc, true) })
		ui.Show(a.replaceOpen, func() {
			ui.TextInput(a.replaceText).Placeholder("Replace…").Label("Replace").Style(s.Width(180))
			ui.Button("Replace").OnClick(func() { a.replaceCurrent(doc) })
			ui.Button("All").Tooltip("Replace all").OnClick(func() { a.replaceAll(doc) })
		})
		ui.Box().Style(s.Grow(1))
		ghostBtn("×", "Close find", func() {
			a.findOpen.Set(false)
			a.replaceOpen.Set(false)
		})
	})
}

// findIn returns rune index of the next match of needle in text starting at
// from (wrapping), honoring reverse. Empty needle → -1.
func findIn(text, needle string, from int, reverse bool) int {
	if needle == "" {
		return -1
	}
	runes := []rune(text)
	n := []rune(needle)
	if len(n) == 0 || len(n) > len(runes) {
		return -1
	}
	if reverse {
		start := from - 1
		if start >= len(runes) {
			start = len(runes) - 1
		}
		for i := start; i >= 0; i-- {
			if matchAt(runes, n, i) {
				return i
			}
		}
		for i := len(runes) - 1; i > from; i-- {
			if matchAt(runes, n, i) {
				return i
			}
		}
		return -1
	}
	for i := from; i+len(n) <= len(runes); i++ {
		if matchAt(runes, n, i) {
			return i
		}
	}
	for i := 0; i < from && i+len(n) <= len(runes); i++ {
		if matchAt(runes, n, i) {
			return i
		}
	}
	return -1
}

func matchAt(hay, needle []rune, i int) bool {
	if i+len(needle) > len(hay) {
		return false
	}
	for j, r := range needle {
		if hay[i+j] != r {
			return false
		}
	}
	return true
}

func (a *app) findNext(doc *richtext.Document, reverse bool) {
	q := a.findQuery.Peek()
	if q == "" {
		return
	}
	text := doc.Text().PlainText()
	_, caret := doc.Selection()
	idx := findIn(text, q, caret, reverse)
	if idx < 0 {
		a.status(fmt.Sprintf("“%s” not found", q))
		return
	}
	end := idx + len([]rune(q))
	doc.SetSelection(idx, end)
	a.status(fmt.Sprintf("Found “%s”", q))
}

func (a *app) replaceCurrent(doc *richtext.Document) {
	q := a.findQuery.Peek()
	rep := a.replaceText.Peek()
	if q == "" {
		return
	}
	anchor, caret := doc.Selection()
	lo, hi := anchor, caret
	if lo > hi {
		lo, hi = hi, lo
	}
	text := doc.Text().PlainText()
	runes := []rune(text)
	if lo < 0 || hi > len(runes) {
		return
	}
	sel := string(runes[lo:hi])
	if sel == q {
		doc.InsertText(rep)
	}
	a.findNext(doc, false)
}

func (a *app) replaceAll(doc *richtext.Document) {
	q := a.findQuery.Peek()
	rep := a.replaceText.Peek()
	if q == "" {
		return
	}
	text := doc.Text().PlainText()
	count := strings.Count(text, q)
	if count == 0 {
		a.status(fmt.Sprintf("“%s” not found", q))
		return
	}
	doc.Edit(func(e *richtext.Edit) {
		runes := []rune(text)
		needle := []rune(q)
		var positions []int
		for i := 0; i+len(needle) <= len(runes); i++ {
			if matchAt(runes, needle, i) {
				positions = append(positions, i)
			}
		}
		for i := len(positions) - 1; i >= 0; i-- {
			p := positions[i]
			e.ReplaceString(p, p+len(needle), rep, richtext.Attributes{})
		}
	})
	a.status(fmt.Sprintf("Replaced %d occurrence(s)", count))
}
