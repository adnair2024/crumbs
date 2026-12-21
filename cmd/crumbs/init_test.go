package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/sync"
)

func TestInitScaffoldsAndWritesPointer(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if code := runInit(dir, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}

	for _, rel := range []string{".crumbs/index.md", ".crumbs/modules/testing.md", ".crumbs/.gitignore", "CLAUDE.md", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
		t.Error("AGENTS.md written without --agent codex")
	}

	c, err := spec.Load(filepath.Join(dir, ".crumbs"))
	if err != nil {
		t.Fatalf("scaffold doesn't load: %v", err)
	}
	if w := c.Warnings(); len(w) != 0 {
		t.Errorf("scaffold has warnings: %q", w)
	}
	pointer, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if !sync.IsManaged(pointer) || !strings.Contains(string(pointer), ".crumbs/modules/testing.md") {
		t.Errorf("pointer file:\n%s", pointer)
	}
}

func TestInitKeepsExistingCrumbs(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, ".crumbs", "index.md")
	if err := os.MkdirAll(filepath.Dir(index), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, []byte("# Mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	if code := runInit(dir, []string{"--agent", "all"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	got, _ := os.ReadFile(index)
	if string(got) != "# Mine\n" {
		t.Errorf("index.md overwritten: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".crumbs", "modules", "testing.md")); err == nil {
		t.Error("starter module added to an existing crumbs folder")
	}
	for _, f := range []string{"CLAUDE.md", "AGENTS.md"} {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil || !strings.Contains(string(data), "# Mine") {
			t.Errorf("%s not built from the existing index: %v\n%s", f, err, data)
		}
	}
}

func TestInitRefusesHandWrittenPointer(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(mine, []byte("# hand written\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := runInit(dir, nil, &out, &errOut); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "isn't managed by crumbs") {
		t.Errorf("stderr = %q", errOut.String())
	}
	got, _ := os.ReadFile(mine)
	if string(got) != "# hand written\n" {
		t.Errorf("CLAUDE.md changed: %q", got)
	}
	if !strings.Contains(errOut.String(), "crumbs split --replace CLAUDE.md") {
		t.Errorf("no split hint: %q", errOut.String())
	}
	// Nothing else is written, so split can still run afterwards.
	for _, p := range []string{spec.Dir, ".claude"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
			t.Errorf("%s written despite the refusal", p)
		}
	}
}

func TestInitUnknownAgent(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runInit(t.TempDir(), []string{"--agent", "gpt"}, &out, &errOut); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestInitInstallsHooksOnlyForClaude(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if code := runInit(dir, []string{"--agent", "codex"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude")); err == nil {
		t.Error("Claude hooks installed for --agent codex")
	}

	if code := runInit(dir, []string{"--agent", "claude", "--no-hooks"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude")); err == nil {
		t.Error("hooks installed despite --no-hooks")
	}

	out.Reset()
	if code := runInit(dir, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	settings, _ := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
	if !strings.Contains(string(settings), "crumbs hook --agent claude") {
		t.Errorf("settings:\n%s", settings)
	}
	if strings.Contains(string(settings), "statusLine") {
		t.Error("init set the status line itself")
	}
	if !strings.Contains(out.String(), `"command": "crumbs stats --statusline"`) {
		t.Errorf("no status line hint:\n%s", out.String())
	}
	command, err := os.ReadFile(filepath.Join(dir, ".claude", "commands", "crumbs.md"))
	if err != nil || !strings.Contains(string(command), "crumbs stats --session") {
		t.Errorf("/crumbs command not installed: %v\n%s", err, command)
	}
	out.Reset()
	runInit(dir, nil, &out, &errOut)
	if !strings.Contains(out.String(), "already has crumbs hooks") {
		t.Errorf("rerun output:\n%s", out.String())
	}
}

func TestInitKeepsUserCommandAndStatusLine(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".claude/commands/crumbs.md": "my own command\n",
		".claude/settings.json":      `{"statusLine": {"type": "command", "command": "~/bin/status"}}`,
	})
	var out, errOut bytes.Buffer
	if code := runInit(dir, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if got, _ := os.ReadFile(filepath.Join(dir, ".claude", "commands", "crumbs.md")); string(got) != "my own command\n" {
		t.Errorf("command overwritten: %q", got)
	}
	settings, _ := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
	if !strings.Contains(string(settings), "~/bin/status") {
		t.Errorf("status line changed:\n%s", settings)
	}
	if strings.Contains(out.String(), "crumbs stats --statusline") {
		t.Errorf("hint shown though a status line is set:\n%s", out.String())
	}
}

func TestInitReportsBadSettings(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{".claude/settings.json": "{not json"})
	var out, errOut bytes.Buffer
	if code := runInit(dir, nil, &out, &errOut); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "couldn't add crumbs hooks") {
		t.Errorf("stderr = %q", errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); err != nil {
		t.Error("pointer not written when only the hooks failed")
	}
}
