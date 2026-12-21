package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adnair2024/crumbs/internal/sync"
)

func TestSyncRebuildsManagedPointers(t *testing.T) {
	dir := whyRepo(t)
	var out, errOut bytes.Buffer
	if code := runInit(dir, []string{"--no-hooks"}, &out, &errOut); code != 0 {
		t.Fatalf("init exit %d: %s", code, errOut.String())
	}
	writeTree(t, dir, map[string]string{".crumbs/index.md": "# Map\n\n- new rule\n"})

	out.Reset()
	errOut.Reset()
	// Run from a subfolder: sync finds the crumbs root above it.
	sub := filepath.Join(dir, "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if code := runSync(sub, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if !sync.IsManaged(got) || !strings.Contains(string(got), "- new rule") {
		t.Errorf("CLAUDE.md not rebuilt:\n%s", got)
	}
	if !strings.Contains(out.String(), "CLAUDE.md rebuilt") {
		t.Errorf("stdout = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
		t.Error("AGENTS.md created without --agent")
	}

	out.Reset()
	if code := runSync(dir, nil, &out, &errOut); code != 0 || !strings.Contains(out.String(), "up to date") {
		t.Errorf("second sync: exit %d, %q", code, out.String())
	}
}

func TestSyncAgentCreatesAndSkipsHandWritten(t *testing.T) {
	dir := whyRepo(t)
	writeTree(t, dir, map[string]string{"CLAUDE.md": "# mine\n"})
	var out, errOut bytes.Buffer
	if code := runSync(dir, []string{"--agent", "all"}, &out, &errOut); code != 1 {
		t.Fatalf("exit %d, want 1 for the hand-written file", code)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md")); string(got) != "# mine\n" {
		t.Errorf("hand-written CLAUDE.md changed: %q", got)
	}
	got, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil || !sync.IsManaged(got) {
		t.Errorf("AGENTS.md not created: %v", err)
	}
}

func TestSyncWithoutCrumbs(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runSync(t.TempDir(), nil, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "crumbs init") {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}
