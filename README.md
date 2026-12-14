# MarkMyGo

A native Markdown editor for Windows, macOS and Linux, built entirely in Go
on [MyGo](https://github.com/egoist/mygo) — **no webview**. The editor is a
WYSIWYG rich-text surface (`ui/richtext`) in the spirit of Typora: type
`# ` for a heading, `**bold**` for emphasis, `- ` for a list, and see the
result immediately. Files are saved back as Markdown (CommonMark + GitHub
extensions: tables, task lists, strikethrough).

## Layout

Three panes, left to right:

1. **Files** — the open folder's tree (`*.md`, `*.markdown`, `*.txt`, …),
   with filter, new file/folder, rename and delete.
2. **Outline** — headings of the current document; click to jump.
3. **Editor** — tabs, formatting toolbar, find & replace bar, status bar.

## Features

- **Files**: new/open/save/save-as, open folder, multi-tab editing,
  recent files & folders, unsaved-change prompts, periodic autosave
  backups (`markmygo-data/backups/`).
- **Editing**: headings, bold/italic/underline/strikethrough/code, links
  (⌘K), bulleted/numbered/task lists, quotes, code blocks, tables
  (Tab between cells), image attachments, full undo/redo, IME support,
  Markdown typing shortcuts.
- **Find & replace** (⌘F / ⌘⌥F), word/character counts, export to a
  standalone HTML page, copy as Markdown/HTML/plain text.
- **Appearance**: follows the OS light/dark appearance automatically
  (or force light/dark), editor font family/size/line height, font-size
  zoom from the toolbar, hideable panes (⌘P files, ⌘⇧L outline).
- **Portable data**: settings, recents and backups live beside the
  executable in `markmygo-data/` by default; nothing is written to
  AppData, `~/.config` or caches. Set `MARKMYGO_DATA_DIR` to override,
  put a `portable.txt` next to the binary to force portable mode, or run
  from a read-only location (e.g. a macOS `.app` bundle) to fall back to
  the OS config directory.

## Build & run

Requires Go 1.27.3+ (see `go.mod`).

```sh
go mod tidy   # once, resolves MyGo and its dependencies
go run .
```

## Releases (GitHub Actions)

Every push to `main` automatically builds portable archives for Windows,
macOS and Linux on both `amd64` and `arm64`, publishes them — with
`checksums.txt` — as a GitHub Release, and stamps the version into the
binary. The version is derived from the workflow run number
(`v0.1.<run_number>`: first push `v0.1.1`, next `v0.1.2`, …); no manual
tagging is needed. Pull requests cross-build all six targets in CI
(`.github/workflows/ci.yml`). Binaries are unsigned; macOS needs
right-click → Open the first time, Windows may show SmartScreen.

## Known limits

- The editing model is rich text, not raw Markdown text: saving
  re-generates Markdown, so raw HTML, math rendering, front matter and
  exact blank-line layout are normalized on save. Colors, fonts and
  alignment have no Markdown form and are dropped on export.
- Math shows as TeX source; code-block syntax highlighting inside the
  editor is not applied (the read-only `ui/markdown` view highlights).

## Shortcuts

| Action | Shortcut |
|---|---|
| New / Open / Open folder | ⌘N / ⌘O / ⌘⇧O |
| Save / Save as | ⌘S / ⌘⇧S |
| Close tab | ⌘W |
| Find / Find & replace | ⌘F / ⌘⌥F |
| Files pane / Outline pane | ⌘P / ⌘⇧L |
| Settings | ⌘, |
| Bold / Italic / Underline / Strikethrough / Code / Link | ⌘B / ⌘I / ⌘U / ⌘⇧X / ⌘E / ⌘K |
