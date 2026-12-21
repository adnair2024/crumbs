package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree creates files under dir from a map of slash paths to contents.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func whyRepo(t *testing.T) string {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".crumbs/index.md":            "# Map\n\n- auth\n- db\n",
		".crumbs/modules/auth.md":     "---\npaths: [\"src/auth/**\"]\ntriggers: [oauth]\n---\n# Auth\nline\n",
		".crumbs/modules/database.md": "---\npaths: [\"db/**\"]\ntriggers: [migration]\n---\n# DB\n",
		"src/auth/login.go":           "package auth\n",
	})
	return dir
}

func TestWhyPathAndTask(t *testing.T) {
	dir := whyRepo(t)
	var out, errOut bytes.Buffer
	code := runWhy(dir, []string{"src/auth/login.go", "add a migration"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"always  .crumbs/index.md",
		"src/auth/login.go matches src/auth/**",
		`task mentions "migration"`,
		"2 of 2 modules would load",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
}

func TestWhyFromSubdirectory(t *testing.T) {
	dir := whyRepo(t)
	var out, errOut bytes.Buffer
	sub := filepath.Join(dir, "src", "auth")
	if code := runWhy(sub, []string{"login.go"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "src/auth/login.go matches src/auth/**") {
		t.Errorf("path not resolved against the repo root:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "· skip  .crumbs/modules/database.md\n") {
		t.Errorf("unmatched module not listed as skipped:\n%s", out.String())
	}
}

func TestWhyNoMatch(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runWhy(whyRepo(t), []string{"--task", "README.md"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), "No module matched") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestWhyErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runWhy(whyRepo(t), nil, &out, &errOut); code != 2 {
		t.Errorf("no args: exit %d, want 2", code)
	}
	if code := runWhy(t.TempDir(), []string{"x.go"}, &out, &errOut); code != 1 {
		t.Errorf("no .crumbs: exit %d, want 1", code)
	}
}

func TestLooksLikePath(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"Makefile": ""})
	for arg, want := range map[string]bool{
		"src/auth":         true,
		"login.go":         true,
		"Makefile":         true,
		"oauth":            false,
		"fix the db":       false,
		".env":             false,
		"src/a b/login.go": false,
	} {
		if got := looksLikePath(dir, arg); got != want {
			t.Errorf("looksLikePath(%q) = %v, want %v", arg, got, want)
		}
	}
}
