package split

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{
		"main.go", "internal/spec/match.go", "internal/tui/styles.go",
		"node_modules/pkg/index.js", ".git/HEAD", "Makefile",
	} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := ScanRepo(root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestScanRepoSkipsNoise(t *testing.T) {
	r := testRepo(t)
	if r.isFile("node_modules/pkg/index.js") || r.isFile(".git/HEAD") {
		t.Error("walked into node_modules or .git")
	}
	if !r.isFile("internal/spec/match.go") || !r.isDir("internal/spec") {
		t.Error("missing real files")
	}
}

func TestGuessPaths(t *testing.T) {
	r := testRepo(t)
	tests := []struct {
		text string
		want []string
	}{
		{"Login lives in `src/auth/`.", []string{"src/auth/**"}},
		{"See internal/spec for parsing.", []string{"internal/spec/**"}},
		{"Edit internal/spec/match.go and internal/spec/", []string{"internal/spec/**"}},
		{"Put styles in styles.go.", []string{"**/styles.go"}},
		{"Tests live in *_test.go files", []string{"**/*_test.go"}},
		{"Run make via the Makefile", []string{"Makefile"}},
		{"docs/api.md (planned)", []string{"docs/api.md"}},
		{"Use ./cmd/crumbs/main.go", []string{"cmd/crumbs/main.go"}},
		{"Read/write and/or io/fs text/plain", nil},
		{"See https://example.com/a/b.html and github.com/x/y", nil},
		{"Never touch /etc/ssh/sshd_config or ~/.ssh/config", nil},
		{"Go 1.24, v1.3.x, e.g. this", nil},
		{"Edit .crumbs/index.md, not CLAUDE.md or docs/AGENTS.md", nil},
		{"`go test ./...`", nil},
	}
	for _, tt := range tests {
		if got := GuessPaths(tt.text, r); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("GuessPaths(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestGuessPathsNoRepo(t *testing.T) {
	got := GuessPaths("Handlers live in src/api/ and helpers in lib/util.ts; see styles.go", nil)
	want := []string{"src/api/**", "lib/util.ts"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGuessTriggers(t *testing.T) {
	for heading, want := range map[string][]string{
		"Database migrations":             {"database", "migrations"},
		"How to use the `auth` service":   {"auth", "service"},
		"Notes":                           nil,
		"TUI guidelines (Playful & lean)": {"tui", "playful", "lean"},
		"Adding a check, step by step":    {"check", "step"},
	} {
		if got := GuessTriggers(heading); !reflect.DeepEqual(got, want) {
			t.Errorf("GuessTriggers(%q) = %q, want %q", heading, got, want)
		}
	}
}
