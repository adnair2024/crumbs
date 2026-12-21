package spec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func sampleFS() fstest.MapFS {
	return fstest.MapFS{
		"index.md": {Data: []byte("# Project\n\n- auth: login and sessions\n")},
		"modules/auth.md": {Data: []byte(
			"---\npaths:\n  - src/auth/**\ntriggers:\n  - oauth\n  - session\n---\n# Auth\n")},
		"modules/backend/database.md": {Data: []byte(
			"---\npaths: [db/**]\n---\n# Database\n")},
		"modules/notes.txt": {Data: []byte("ignored, not markdown")},
	}
}

func TestLoadFS(t *testing.T) {
	c, err := LoadFS(sampleFS())
	if err != nil {
		t.Fatal(err)
	}
	if c.Index.Lines != 3 {
		t.Errorf("index lines = %d, want 3", c.Index.Lines)
	}
	if len(c.Modules) != 2 {
		t.Fatalf("got %d modules, want 2", len(c.Modules))
	}
	if c.Modules[0].Name != "auth" || c.Modules[1].Name != "backend/database" {
		t.Errorf("module names = %q, %q", c.Modules[0].Name, c.Modules[1].Name)
	}
	if c.Modules[1].Path != "modules/backend/database.md" {
		t.Errorf("module path = %q", c.Modules[1].Path)
	}
	if c.Modules[0].Body != "# Auth\n" {
		t.Errorf("module body = %q", c.Modules[0].Body)
	}
	if w := c.Warnings(); len(w) != 0 {
		t.Errorf("unexpected warnings: %q", w)
	}
}

func TestLoadFSWithoutModules(t *testing.T) {
	c, err := LoadFS(fstest.MapFS{"index.md": {Data: []byte("# Hi\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Modules) != 0 {
		t.Errorf("got %d modules, want 0", len(c.Modules))
	}
}

func TestLoadFSMissingIndex(t *testing.T) {
	_, err := LoadFS(fstest.MapFS{"modules/auth.md": {Data: []byte("# Auth\n")}})
	if !errors.Is(err, ErrNoIndex) {
		t.Errorf("err = %v, want ErrNoIndex", err)
	}
}

func TestLoadFSBadFrontmatterNamesFile(t *testing.T) {
	fsys := fstest.MapFS{
		"index.md":        {Data: []byte("# Hi\n")},
		"modules/bad.md":  {Data: []byte("---\npaths:\n  - a\n")},
		"modules/good.md": {Data: []byte("# fine\n")},
	}
	_, err := LoadFS(fsys)
	if err == nil || !strings.Contains(err.Error(), "modules/bad.md") {
		t.Errorf("err = %v, want it to name modules/bad.md", err)
	}
}

func TestWarnings(t *testing.T) {
	c := &Crumbs{
		Index:   Index{Lines: MaxIndexLines + 1},
		Modules: []Module{{Name: "orphan", Path: "modules/orphan.md"}},
	}
	w := c.Warnings()
	if len(w) != 2 {
		t.Fatalf("got %d warnings, want 2: %q", len(w), w)
	}
	if !strings.Contains(w[0], "index.md") || !strings.Contains(w[1], "never be loaded") {
		t.Errorf("warnings = %q", w)
	}
}

func TestModuleMatchPath(t *testing.T) {
	m := Module{Frontmatter: Frontmatter{Paths: []string{"docs/*.md", "src/auth/**"}}}
	if p, ok := m.MatchPath("src/auth/oauth.go"); !ok || p != "src/auth/**" {
		t.Errorf("MatchPath = %q, %v", p, ok)
	}
	if _, ok := m.MatchPath("src/api/user.go"); ok {
		t.Error("unexpected match for src/api/user.go")
	}
}

func TestModuleMatchTask(t *testing.T) {
	m := Module{Frontmatter: Frontmatter{Triggers: []string{"OAuth", "rate limit"}}}
	cases := map[string]bool{
		"fix the oauth callback":       true,
		"Add a Rate Limit to /login":   true,
		"rename oauthClient":           false,
		"update the ratelimiter":       false,
		"nothing relevant in this one": false,
	}
	for text, want := range cases {
		if _, got := m.MatchTask(text); got != want {
			t.Errorf("MatchTask(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, Dir, IndexFile), []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "src", "auth")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Find(deep)
	if err != nil || got != root {
		t.Errorf("Find(%s) = %q, %v; want %q", deep, got, err, root)
	}
	if _, err := Find(t.TempDir()); !errors.Is(err, ErrNoIndex) {
		t.Errorf("Find in empty dir: err = %v, want ErrNoIndex", err)
	}
}
