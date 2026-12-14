package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// dataDir resolves where MarkMyGo keeps its own files. Resolution order:
//  1. $MARKMYGO_DATA_DIR
//  2. a "portable.txt" marker beside the executable, or an env var
//  3. the folder beside the executable (portable builds, plain `go run`
//     inside this repo) — dataDirectory is <exeDir>/markmygo-data
//  4. the OS user config dir, subfolder "MarkMyGo"
//
// Installed builds (macOS .app bundles) fall back to the OS config dir
// because the bundle folder is read-only.
func dataDir() string {
	if d := os.Getenv("MARKMYGO_DATA_DIR"); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		// macOS .app: <App>.app/Contents/MacOS/markmygo — data beside
		// the .app, not inside the bundle (which is read-only).
		if strings.HasSuffix(dir, filepath.Join("Contents", "MacOS")) {
			dir = filepath.Dir(filepath.Dir(filepath.Dir(dir)))
		}
		if _, err := os.Stat(filepath.Join(dir, "portable.txt")); err == nil {
			return filepath.Join(dir, "markmygo-data")
		}
		// No marker: still prefer beside the executable when writable,
		// so a plain `go run` or a bare binary keeps everything local.
		if writable(dir) {
			return filepath.Join(dir, "markmygo-data")
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "MarkMyGo")
	}
	return "markmygo-data"
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".markmygo-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// settings is everything MarkMyGo persists between runs.
type settings struct {
	Theme        string   `json:"theme,omitempty"` // system|light|dark
	FontFamily   string   `json:"fontFamily,omitempty"`
	FontSize     float32  `json:"fontSize,omitempty"`
	LineHeight   float32  `json:"lineHeight,omitempty"`
	WordWrap     bool     `json:"wordWrap,omitempty"`
	Recent       []string `json:"recent,omitempty"`
	RecentDirs   []string `json:"recentDirs,omitempty"`
	LastFolder   string   `json:"lastFolder,omitempty"`
	ShowFiles    bool     `json:"showFiles"`
	ShowOutline  bool     `json:"showOutline"`
	FilesWidth   float32  `json:"filesWidth,omitempty"`
	OutlineWidth float32  `json:"outlineWidth,omitempty"`
	FocusMode    bool     `json:"focusMode,omitempty"`
	Path         string   `json:"-"` // where settings.json lives
}

func (s *settings) themeSource() mygo.ThemeSource {
	switch s.Theme {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func loadSettings() *settings {
	s := &settings{
		FontFamily:   "",
		FontSize:     16,
		LineHeight:   1.7,
		ShowFiles:    true,
		ShowOutline:  true,
		FilesWidth:   260,
		OutlineWidth: 220,
	}
	s.Path = filepath.Join(dataDir(), "settings.json")
	// Unmarshal into a shadow struct so absent keys keep the defaults
	// above (a plain Unmarshal would zero ShowFiles on a fresh file).
	if b, err := os.ReadFile(s.Path); err == nil {
		var raw struct {
			Theme        *string  `json:"theme"`
			FontFamily   *string  `json:"fontFamily"`
			FontSize     *float32 `json:"fontSize"`
			LineHeight   *float32 `json:"lineHeight"`
			WordWrap     *bool    `json:"wordWrap"`
			Recent       []string `json:"recent"`
			RecentDirs   []string `json:"recentDirs"`
			LastFolder   *string  `json:"lastFolder"`
			ShowFiles    *bool    `json:"showFiles"`
			ShowOutline  *bool    `json:"showOutline"`
			FilesWidth   *float32 `json:"filesWidth"`
			OutlineWidth *float32 `json:"outlineWidth"`
			FocusMode    *bool    `json:"focusMode"`
		}
		if json.Unmarshal(b, &raw) == nil {
			if raw.Theme != nil {
				s.Theme = *raw.Theme
			}
			if raw.FontFamily != nil {
				s.FontFamily = *raw.FontFamily
			}
			if raw.FontSize != nil {
				s.FontSize = *raw.FontSize
			}
			if raw.LineHeight != nil {
				s.LineHeight = *raw.LineHeight
			}
			if raw.WordWrap != nil {
				s.WordWrap = *raw.WordWrap
			}
			s.Recent = raw.Recent
			s.RecentDirs = raw.RecentDirs
			if raw.LastFolder != nil {
				s.LastFolder = *raw.LastFolder
			}
			if raw.ShowFiles != nil {
				s.ShowFiles = *raw.ShowFiles
			}
			if raw.ShowOutline != nil {
				s.ShowOutline = *raw.ShowOutline
			}
			if raw.FilesWidth != nil {
				s.FilesWidth = *raw.FilesWidth
			}
			if raw.OutlineWidth != nil {
				s.OutlineWidth = *raw.OutlineWidth
			}
			if raw.FocusMode != nil {
				s.FocusMode = *raw.FocusMode
			}
		}
	}
	if s.FontSize <= 0 {
		s.FontSize = 16
	}
	if s.LineHeight <= 0 {
		s.LineHeight = 1.7
	}
	if s.FilesWidth < 180 || s.FilesWidth > 420 {
		s.FilesWidth = 260
	}
	if s.OutlineWidth < 160 || s.OutlineWidth > 360 {
		s.OutlineWidth = 220
	}
	return s
}

func (s *settings) save() {
	if s.Path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	tmp := s.Path + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, s.Path) // atomic-ish swap
	}
}

// --- backup -----------------------------------------------------------------

// backupDir is where autosave backups of open documents live.
func (a *app) backupDir() string { return filepath.Join(dataDir(), "backups") }

// writeBackup snapshots the current document text beside the settings, so a
// crash never loses more than the last few seconds. Filename encodes the
// target path and time; MarkMyGo cleans stale backups at startup.
func (a *app) writeBackup(text string) {
	dir := a.backupDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	name := "autosave-" + time.Now().Format("20060102-150405") + ".md"
	_ = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	// Keep at most the 20 newest backups.
	entries, _ := os.ReadDir(dir)
	if len(entries) > 20 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sortStrings(names)
		for _, old := range names[:len(names)-20] {
			_ = os.Remove(filepath.Join(dir, old))
		}
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// --- platform helpers -------------------------------------------------------

// revealInFileManager selects path in the OS file manager (best effort).
func revealInFileManager(path string) {
	switch runtime.GOOS {
	case "windows":
		// explorer /select, needs the path quoted by exec.
		runDetached("explorer", "/select,"+path)
	case "darwin":
		runDetached("open", "-R", path)
	default:
		runDetached("xdg-open", filepath.Dir(path))
	}
}

// openWithDefault opens path with the OS default application.
func openWithDefault(path string) {
	switch runtime.GOOS {
	case "windows":
		runDetached("cmd", "/c", "start", "", path)
	case "darwin":
		runDetached("open", path)
	default:
		runDetached("xdg-open", path)
	}
}
