package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// --- file tree ---------------------------------------------------------------

// fileNode is one row of the file pane: a folder or a markdown-ish file.
type fileNode struct {
	Path     string
	Name     string
	IsDir    bool
	Depth    int
	Expanded bool
	Hidden   bool // shown only when the filter matches (animals)
}

// isMarkdownFile reports whether name looks like a note MarkMyGo edits.
func isMarkdownFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".txt", ".mdown", ".mkd":
		return true
	}
	return false
}

// scanFolder builds the flat, depth-first row list for the file pane.
// Folders come first, then files, both alphabetically. dot-folders are
// skipped; files starting with "." are kept but dimmed by the view.
func scanFolder(root string, expanded map[string]bool, filter string) []fileNode {
	var out []fileNode
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var dirs, files []os.DirEntry
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() && strings.HasPrefix(name, ".") {
				continue
			}
			if e.IsDir() {
				dirs = append(dirs, e)
			} else if isMarkdownFile(name) {
				files = append(files, e)
			}
		}
		sort.Slice(dirs, func(i, j int) bool {
			return strings.ToLower(dirs[i].Name()) < strings.ToLower(dirs[j].Name())
		})
		sort.Slice(files, func(i, j int) bool {
			return strings.ToLower(files[i].Name()) < strings.ToLower(files[j].Name())
		})
		for _, e := range dirs {
			p := filepath.Join(dir, e.Name())
			out = append(out, fileNode{Path: p, Name: e.Name(), IsDir: true, Depth: depth, Expanded: expanded[p]})
			if expanded[p] {
				walk(p, depth+1)
			}
		}
		for _, e := range files {
			p := filepath.Join(dir, e.Name())
			out = append(out, fileNode{Path: p, Name: e.Name(), Depth: depth})
		}
	}
	walk(root, 0)
	if filter != "" {
		f := strings.ToLower(filter)
		kept := out[:0]
		for _, n := range out {
			if strings.Contains(strings.ToLower(n.Name), f) {
				kept = append(kept, n)
			}
		}
		out = kept
	}
	return out
}

// --- file operations ---------------------------------------------------------

func readTextFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	// Strip a UTF-8 BOM if present; keep the rest as-is.
	s := string(b)
	s = strings.TrimPrefix(s, "\ufeff")
	return s, nil
}

func writeTextFile(path, text string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// createFile makes an empty markdown file in dir with the given name
// (extension appended when missing). Returns its path.
func createFile(dir, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", os.ErrInvalid
	}
	if !isMarkdownFile(name) {
		name += ".md"
	}
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); err == nil {
		return p, os.ErrExist
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// createFolder makes a folder in dir.
func createFolder(dir, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", os.ErrInvalid
	}
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", err
	}
	return p, nil
}

// renamePath renames old to newName (a name, not a full path) in its folder.
func renamePath(old, newName string) (string, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" || newName == filepath.Base(old) {
		return old, nil
	}
	// Keep the extension when the user renamed only the stem.
	if filepath.Ext(newName) == "" && filepath.Ext(old) != "" {
		newName += filepath.Ext(old)
	}
	target := filepath.Join(filepath.Dir(old), newName)
	if _, err := os.Stat(target); err == nil {
		return "", os.ErrExist
	}
	if err := os.Rename(old, target); err != nil {
		return "", err
	}
	return target, nil
}

// deletePath removes a file or folder (recursively for folders).
func deletePath(path string) error { return os.RemoveAll(path) }

// uniqueName returns name.md, name-1.md, ... that does not exist in dir.
func uniqueName(dir, base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "Untitled"
	}
	stem := base
	if ext := filepath.Ext(stem); ext != "" {
		stem = strings.TrimSuffix(stem, ext)
	}
	for i := 0; ; i++ {
		name := stem + ".md"
		if i > 0 {
			name = stem + "-" + itoa(i) + ".md"
		}
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			return name
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
