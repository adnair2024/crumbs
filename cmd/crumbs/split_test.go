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

const handWritten = `# Guide

## Commands

- make test

## Auth

Login lives in src/auth/ and tokens in src/auth/token.go.
Never log tokens.
Rotate keys monthly.
Sessions last a day.

## Database

Queries live in db/ and use db/query.sql.
Never write raw SQL in handlers.
Add an index for new lookups.
Keep migrations small.
`

func splitRepo(t *testing.T) string {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"CLAUDE.md":         handWritten,
		"src/auth/token.go": "package auth\n",
		"db/query.sql":      "select 1;\n",
	})
	return dir
}

func TestSplitWritesCrumbs(t *testing.T) {
	dir := splitRepo(t)
	var out, errOut bytes.Buffer
	if code := runSplit(dir, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}

	c, err := spec.Load(filepath.Join(dir, ".crumbs"))
	if err != nil {
		t.Fatalf("split output doesn't load: %v", err)
	}
	if len(c.Modules) != 2 {
		t.Fatalf("got %d modules, want 2", len(c.Modules))
	}
	if got := c.Match([]string{"src/auth/login.go"}, ""); len(got) != 1 || got[0].Module.Name != "auth" {
		t.Errorf("auth module doesn't match its folder: %+v", got)
	}
	if got := c.Match(nil, "speed up the database"); len(got) != 1 || got[0].Module.Name != "database" {
		t.Errorf("database module doesn't match its trigger: %+v", got)
	}
	if !strings.Contains(c.Index.Content, "## Commands") {
		t.Errorf("commands left the index:\n%s", c.Index.Content)
	}

	orig, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if string(orig) != handWritten {
		t.Error("CLAUDE.md changed without --replace")
	}
	if !strings.Contains(out.String(), "run `crumbs init`") {
		t.Errorf("no next step in output:\n%s", out.String())
	}
}

func TestSplitDryRunWritesNothing(t *testing.T) {
	dir := splitRepo(t)
	var out, errOut bytes.Buffer
	if code := runSplit(dir, []string{"--dry-run"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".crumbs")); err == nil {
		t.Error(".crumbs written on a dry run")
	}
	for _, want := range []string{"modules/auth.md", "paths src/auth/**", "Dry run: nothing written."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("preview missing %q:\n%s", want, out.String())
		}
	}
}

func TestSplitReplace(t *testing.T) {
	dir := splitRepo(t)
	var out, errOut bytes.Buffer
	if code := runSplit(dir, []string{"--replace"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	pointer, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if !sync.IsManaged(pointer) || !strings.Contains(string(pointer), ".crumbs/modules/auth.md") {
		t.Errorf("CLAUDE.md not replaced by a pointer:\n%s", pointer)
	}
	backup, _ := os.ReadFile(filepath.Join(dir, ".crumbs", ".local", "CLAUDE.md.orig"))
	if string(backup) != handWritten {
		t.Error("original not backed up")
	}

	// Splitting again must refuse rather than touch anything.
	errOut.Reset()
	if code := runSplit(dir, nil, &out, &errOut); code != 1 {
		t.Errorf("second split: exit %d, want 1", code)
	}
}

func TestSplitRefusesExistingCrumbs(t *testing.T) {
	dir := splitRepo(t)
	writeTree(t, dir, map[string]string{".crumbs/index.md": "# Mine\n"})
	var out, errOut bytes.Buffer
	if code := runSplit(dir, nil, &out, &errOut); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "already exists") {
		t.Errorf("stderr = %q", errOut.String())
	}
	got, _ := os.ReadFile(filepath.Join(dir, ".crumbs", "index.md"))
	if string(got) != "# Mine\n" {
		t.Error("existing index.md overwritten")
	}
}

func TestSplitRefusesModuleClash(t *testing.T) {
	dir := splitRepo(t)
	writeTree(t, dir, map[string]string{".crumbs/modules/auth.md": "# my notes\n"})
	var out, errOut bytes.Buffer
	if code := runSplit(dir, nil, &out, &errOut); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".crumbs", "index.md")); err == nil {
		t.Error("index written despite the clash")
	}
	got, _ := os.ReadFile(filepath.Join(dir, ".crumbs", "modules", "auth.md"))
	if string(got) != "# my notes\n" {
		t.Error("user module overwritten")
	}
}

func TestSplitPicksAgentsMd(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"AGENTS.md": handWritten})
	var out, errOut bytes.Buffer
	if code := runSplit(dir, []string{"--dry-run"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Splitting AGENTS.md") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestSplitErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runSplit(t.TempDir(), nil, &out, &errOut); code != 1 {
		t.Errorf("nothing to split: exit %d, want 1", code)
	}

	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"CLAUDE.md": sync.Marker + "\n\n# x\n"})
	errOut.Reset()
	if code := runSplit(dir, nil, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "already a crumbs pointer") {
		t.Errorf("managed pointer: exit %d, stderr %q", code, errOut.String())
	}

	if code := runSplit(splitRepo(t), []string{"a.md", "b.md"}, &out, &errOut); code != 2 {
		t.Errorf("two files: exit %d, want 2", code)
	}
}
