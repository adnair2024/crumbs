package sync

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adnair2024/crumbs/internal/spec"
)

func sample() *spec.Crumbs {
	return &spec.Crumbs{
		Index: spec.Index{Content: "# Project\n\nRun `go test ./...`.\n"},
		Modules: []spec.Module{
			{Name: "auth", Path: "modules/auth.md", Frontmatter: spec.Frontmatter{
				Paths: []string{"src/auth/**"}, Triggers: []string{"oauth"}}},
			{Name: "notes", Path: "modules/notes.md"},
		},
	}
}

func TestRender(t *testing.T) {
	out := string(Render(sample()))
	if !strings.HasPrefix(out, Marker+"\n") {
		t.Errorf("missing marker:\n%s", out)
	}
	for _, want := range []string{
		"Run `go test ./...`.",
		"## Breadcrumbs",
		"- `.crumbs/modules/auth.md`: files `src/auth/**`; tasks about `oauth`",
		"- `.crumbs/modules/notes.md`\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q:\n%s", want, out)
		}
	}
}

func TestRenderWithoutModules(t *testing.T) {
	out := string(Render(&spec.Crumbs{Index: spec.Index{Content: "# Hi\n"}}))
	if strings.Contains(out, "Breadcrumbs") {
		t.Errorf("unexpected module section:\n%s", out)
	}
}

func TestWriteCreatesThenSkipsUnchanged(t *testing.T) {
	root := t.TempDir()
	target, _ := TargetFor("claude")

	changed, err := Write(root, target, sample())
	if err != nil || !changed {
		t.Fatalf("first write: changed=%v err=%v", changed, err)
	}
	changed, err = Write(root, target, sample())
	if err != nil || changed {
		t.Fatalf("second write: changed=%v err=%v, want unchanged", changed, err)
	}
}

func TestWriteUpdatesManagedFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(path, []byte(Marker+"\nold\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target, _ := TargetFor("codex")
	changed, err := Write(root, target, sample())
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), "old") {
		t.Errorf("managed file not rewritten:\n%s", got)
	}
}

func TestWriteRefusesHandWrittenFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "CLAUDE.md")
	original := []byte("# My own rules\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	target, _ := TargetFor("claude")
	if _, err := Write(root, target, sample()); !errors.Is(err, ErrUnmanaged) {
		t.Fatalf("err = %v, want ErrUnmanaged", err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(original) {
		t.Errorf("hand-written file was changed:\n%s", got)
	}
}

func TestTargetFor(t *testing.T) {
	if tg, ok := TargetFor("codex"); !ok || tg.File != "AGENTS.md" {
		t.Errorf("TargetFor(codex) = %+v, %v", tg, ok)
	}
	if _, ok := TargetFor("nope"); ok {
		t.Error("TargetFor(nope) should not be found")
	}
}
