package main

import (
	"html"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/richtext"
)

// exportHTML writes the current document as a standalone HTML file.
func (a *app) exportHTML() {
	t := a.current()
	if t == nil {
		return
	}
	base := strings.TrimSuffix(t.name(), filepath.Ext(t.name()))
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.win,
		Title:       "Export as HTML",
		DefaultPath: filepath.Join(a.effectiveFolder(), base+".html"),
		Filters: []mygo.FileFilter{
			{Name: "HTML", Extensions: []string{"html", "htm"}},
		},
	})
	if err != nil || path == "" {
		return
	}
	page := renderHTMLPage(t.doc.Text())
	if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
		mygo.Dialog.Error("Export failed", err.Error())
		return
	}
	a.status("Exported " + filepath.Base(path))
}

// copyAs copies the document in the requested format to the clipboard.
func (a *app) copyAs(format string) {
	t := a.current()
	if t == nil {
		return
	}
	txt := t.doc.Text()
	switch format {
	case "markdown":
		_ = mygo.Clipboard.Write(textData(txt.Markdown()))
	case "html":
		_ = mygo.Clipboard.Write(htmlData(txt.HTML()))
	case "text":
		_ = mygo.Clipboard.Write(textData(txt.PlainText()))
	}
	a.status("Copied as " + format)
}

// renderHTMLPage wraps the rich text's HTML in a minimal styled page.
func renderHTMLPage(t richtext.Text) string {
	title := "Untitled"
	for _, p := range t.Paragraphs() {
		if p.Style.Heading == 1 {
			var sb strings.Builder
			for _, r := range p.Runs {
				sb.WriteString(r.Text)
			}
			if s := strings.TrimSpace(sb.String()); s != "" {
				title = s
			}
			break
		}
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
	b.WriteString("<style>body{font-family:-apple-system,'Segoe UI',Roboto,'Helvetica Neue',Arial,sans-serif;max-width:760px;margin:40px auto;padding:0 20px;line-height:1.7;color:#1f2328;background:#fff}h1,h2,h3{line-height:1.3}code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;background:#eff1f3;padding:.15em .35em;border-radius:4px}pre{background:#f6f8fa;padding:12px;border-radius:8px;overflow:auto}pre code{background:none;padding:0}table{border-collapse:collapse}th,td{border:1px solid #d0d7de;padding:6px 12px}blockquote{border-left:4px solid #d0d7de;margin:0;padding-left:16px;color:#59636e}a{color:#0969da}</style>\n")
	b.WriteString("</head>\n<body>\n")
	b.WriteString(t.HTML())
	b.WriteString("\n</body>\n</html>\n")
	return b.String()
}
