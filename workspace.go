package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// --- file tree model ---------------------------------------------------------

// fileNode is one node of the file tree fed to ui.Tree. Kids are built
// lazily per expansion by scanTree, so the widget only ever walks what
// is visible.
type fileNode struct {
	Path  string
	Name  string
	IsDir bool
	Kids  []*fileNode // nil until scanned (folders)
}

// isMarkdownFile reports whether name looks like a note MarkMyGo edits.
func isMarkdownFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".txt", ".mdown", ".mkd":
		return true
	}
	return false
}

// scanChildren lists dir's immediate children: folders first, then
// markdown files, each alphabetically. Dot-folders are skipped; dot-files
// are kept (they sort first, as in most file managers).
func scanChildren(dir string) []*fileNode {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var dirs, files []*fileNode
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			if strings.HasPrefix(name, ".") {
				continue
			}
			dirs = append(dirs, &fileNode{Path: filepath.Join(dir, name), Name: name, IsDir: true})
		} else if isMarkdownFile(name) {
			files = append(files, &fileNode{Path: filepath.Join(dir, name), Name: name})
		}
	}
	byName := func(list []*fileNode) {
		sort.Slice(list, func(i, j int) bool {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
	}
	byName(dirs)
	byName(files)
	return append(dirs, files...)
}

// ensureKids fills a folder node's children on first use.
func (n *fileNode) ensureKids() {
	if n.IsDir && n.Kids == nil {
		n.Kids = scanChildren(n.Path)
	}
}

// flattenTree walks the (partially built) tree depth-first, returning
// every node at or above the expanded set — used by the filter search
// and by openFolder's "first file" lookup.
func flattenTree(roots []*fileNode, expanded map[string]bool) []*fileNode {
	var out []*fileNode
	var walk func(n *fileNode)
	walk = func(n *fileNode) {
		out = append(out, n)
		if n.IsDir && expanded[n.Path] {
			n.ensureKids()
			for _, k := range n.Kids {
				walk(k)
			}
		}
	}
	for _, r := range roots {
		walk(r)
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
