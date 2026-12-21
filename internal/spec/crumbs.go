package spec

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Layout of a .crumbs/ folder.
const (
	Dir        = ".crumbs"
	IndexFile  = "index.md"
	ModulesDir = "modules"
)

// MaxIndexLines is the soft budget for the always-on index. Past this the
// index stops being a lean map and starts becoming the wall crumbs replaces.
const MaxIndexLines = 100

// ErrNoIndex means the folder has no index.md, so it isn't a crumbs folder.
var ErrNoIndex = errors.New("no " + Dir + "/" + IndexFile + " found (run `crumbs init`)")

// Crumbs is a parsed .crumbs/ folder.
type Crumbs struct {
	Index   Index
	Modules []Module
}

// Index is the always-loaded root file.
type Index struct {
	Content string
	Lines   int
}

// Module is an on-demand context file under modules/.
type Module struct {
	// Name is the path under modules/ without the .md extension, e.g.
	// "auth" or "backend/database".
	Name string
	// Path is the file path relative to the .crumbs/ folder.
	Path string
	Frontmatter
	Body string
}

// Load reads the .crumbs/ folder at dir.
func Load(dir string) (*Crumbs, error) {
	return LoadFS(os.DirFS(dir))
}

// LoadFS reads a .crumbs/ folder from fsys, whose root is the folder itself.
func LoadFS(fsys fs.FS) (*Crumbs, error) {
	raw, err := fs.ReadFile(fsys, IndexFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoIndex
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", IndexFile, err)
	}
	c := &Crumbs{Index: Index{Content: string(raw), Lines: countLines(string(raw))}}

	err = fs.WalkDir(fsys, ModulesDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == ModulesDir && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipDir // modules/ is optional
			}
			return err
		}
		if d.IsDir() || path.Ext(p) != ".md" {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		fm, body, err := ParseFrontmatter(string(data))
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		name := strings.TrimSuffix(strings.TrimPrefix(p, ModulesDir+"/"), ".md")
		c.Modules = append(c.Modules, Module{Name: name, Path: p, Frontmatter: fm, Body: body})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(c.Modules, func(i, j int) bool { return c.Modules[i].Name < c.Modules[j].Name })
	return c, nil
}

// Lines is the number of lines in the module body.
func (m Module) Lines() int { return countLines(m.Body) }

// Find walks up from dir to the nearest folder that holds a .crumbs/index.md
// and returns that folder (the repo root as far as crumbs is concerned).
func Find(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, Dir, IndexFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoIndex
		}
		dir = parent
	}
}

// MatchPath returns the first of the module's path patterns that matches
// file, so callers can show why a module was pulled in.
func (m Module) MatchPath(file string) (pattern string, ok bool) {
	for _, p := range m.Paths {
		if MatchPath(p, file) {
			return p, true
		}
	}
	return "", false
}

// MatchTask returns the first trigger that appears in text as a whole word
// or phrase, ignoring case.
func (m Module) MatchTask(text string) (trigger string, ok bool) {
	lower := strings.ToLower(text)
	for _, t := range m.Triggers {
		if containsWord(lower, strings.ToLower(strings.TrimSpace(t))) {
			return t, true
		}
	}
	return "", false
}

// Warnings lists problems that don't stop crumbs from working but make the
// context less useful: an oversized index, or modules that can never load.
func (c *Crumbs) Warnings() []string {
	var out []string
	if c.Index.Lines > MaxIndexLines {
		out = append(out, fmt.Sprintf("%s is %d lines; keep it under %d and move detail into modules",
			IndexFile, c.Index.Lines, MaxIndexLines))
	}
	for _, m := range c.Modules {
		if len(m.Paths) == 0 && len(m.Triggers) == 0 {
			out = append(out, fmt.Sprintf("%s has no paths or triggers, so it will never be loaded", m.Path))
		}
	}
	return out
}

func containsWord(text, word string) bool {
	if word == "" {
		return false
	}
	for start := 0; ; {
		i := strings.Index(text[start:], word)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(word)
		if !isWordByte(text, i-1) && !isWordByte(text, end) {
			return true
		}
		start = i + 1
	}
}

// isWordByte reports whether s[i] is an ASCII letter, digit, or underscore.
// Out-of-range indexes count as word boundaries.
func isWordByte(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return false
	}
	c := s[i]
	return c == '_' || ('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}
