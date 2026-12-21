package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/adnair2024/crumbs/internal/hooks"
	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/sync"
)

const starterIndex = `# Project map

Always-on context. Keep this file short (under ~100 lines): global rules,
key commands, and one line per module. Put detail in modules/.

## Commands

- Build: ` + "`TODO`" + `
- Test: ` + "`TODO`" + `

## Rules

- TODO: the few rules every task needs.

## Modules

- testing: how tests are written and run
`

const starterModule = `---
paths:
  - "**/*_test.*"
  - "test/**"
triggers:
  - test
  - testing
---
# Testing

Loaded only when the task touches tests. Replace this with how tests are
written and run in this repo.
`

// localIgnore keeps crumbs telemetry out of git.
const localIgnore = ".local/\n"

// runInit scaffolds .crumbs/ in dir (if missing), writes pointer files for
// the chosen agents, and, for Claude Code, adds the crumbs hooks to
// .claude/settings.json. Existing crumbs files are never overwritten.
func runInit(dir string, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("init", flag.ContinueOnError)
	fl.SetOutput(stderr)
	agents := fl.String("agent", "claude", "pointer files to write: "+agentNames()+", or all")
	noHooks := fl.Bool("no-hooks", false, "don't add crumbs hooks to .claude/settings.json")
	if err := fl.Parse(args); err != nil {
		return 2
	}

	targets, err := pickTargets(*agents)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs init:", err)
		return 2
	}

	root := filepath.Join(dir, spec.Dir)
	// A hand-written pointer file means the repo's rules live there, not in
	// .crumbs/ yet. Stop before writing anything: a starter .crumbs/ would
	// block `crumbs split`, and hooks would load modules that don't exist.
	if clash := unmanagedPointers(dir, targets); len(clash) > 0 {
		_, statErr := os.Stat(filepath.Join(root, spec.IndexFile))
		for _, name := range clash {
			if statErr == nil {
				fmt.Fprintf(stderr, "  ! %s already exists and isn't managed by crumbs; "+
					"move anything left in it into %s/%s, delete it, and rerun init\n", name, spec.Dir, spec.IndexFile)
			} else {
				fmt.Fprintf(stderr, "  ! %s already exists and isn't managed by crumbs; "+
					"run `crumbs split --replace %s` to move its rules into %s/, then rerun init\n", name, name, spec.Dir)
			}
		}
		fmt.Fprintln(stderr, "crumbs init: nothing written")
		return 1
	}

	files := []struct{ path, content string }{
		{filepath.Join(root, spec.IndexFile), starterIndex},
		{filepath.Join(root, spec.ModulesDir, "testing.md"), starterModule},
		{filepath.Join(root, ".gitignore"), localIgnore},
	}
	if _, err := os.Stat(filepath.Join(root, spec.IndexFile)); err == nil {
		files = files[2:] // existing crumbs folder: only add what's missing
	}
	for _, f := range files {
		created, err := writeIfMissing(f.path, f.content)
		if err != nil {
			fmt.Fprintln(stderr, "crumbs init:", err)
			return 1
		}
		if created {
			rel, _ := filepath.Rel(dir, f.path)
			fmt.Fprintf(stdout, "  + %s\n", filepath.ToSlash(rel))
		}
	}

	c, err := spec.Load(root)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs init:", err)
		return 1
	}

	code := 0
	for _, t := range targets {
		changed, err := sync.Write(dir, t, c)
		switch {
		case errors.Is(err, sync.ErrUnmanaged):
			fmt.Fprintf(stderr, "  ! %s already exists and isn't managed by crumbs; "+
				"move its rules into %s/%s, delete it, and rerun init\n", t.File, spec.Dir, spec.IndexFile)
			code = 1
		case err != nil:
			fmt.Fprintln(stderr, "crumbs init:", err)
			return 1
		case changed:
			fmt.Fprintf(stdout, "  + %s (managed)\n", t.File)
		default:
			fmt.Fprintf(stdout, "  = %s is up to date\n", t.File)
		}
	}
	if !*noHooks && hasAgent(targets, "claude") {
		settings := filepath.Join(dir, ".claude", "settings.json")
		changed, err := hooks.InstallClaude(settings)
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "  ! couldn't add crumbs hooks: %v\n    fix the file or rerun with --no-hooks\n", err)
			code = 1
		case changed:
			fmt.Fprintln(stdout, "  + .claude/settings.json (crumbs hooks load modules as Claude works)")
		default:
			fmt.Fprintln(stdout, "  = .claude/settings.json already has crumbs hooks")
		}

		command := filepath.Join(dir, ".claude", "commands", "crumbs.md")
		created, err := writeIfMissing(command, hooks.ClaudeSlashCommand)
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "  ! couldn't add the /crumbs command: %v\n", err)
			code = 1
		case created:
			fmt.Fprintln(stdout, "  + .claude/commands/crumbs.md (type /crumbs in Claude Code to see what loaded)")
		}
		// The status line is one setting per user, so crumbs never sets
		// it; it only says how.
		if code == 0 && !hooks.HasStatusLine(settings) {
			fmt.Fprintln(stdout, "\nOptional: show crumbs in Claude Code's status line by adding this to .claude/settings.json:")
			fmt.Fprintln(stdout, `  "statusLine": {"type": "command", "command": "crumbs stats --statusline"}`)
		}
	}
	if code == 0 {
		fmt.Fprintln(stdout, "crumbs: trail laid. Edit .crumbs/index.md to get started.")
	}
	return code
}

// unmanagedPointers lists the targets' pointer files that exist but weren't
// written by crumbs.
func unmanagedPointers(dir string, targets []sync.Target) []string {
	var out []string
	for _, t := range targets {
		raw, err := os.ReadFile(filepath.Join(dir, t.File))
		if err == nil && !sync.IsManaged(raw) {
			out = append(out, t.File)
		}
	}
	return out
}

func hasAgent(targets []sync.Target, agent string) bool {
	for _, t := range targets {
		if t.Agent == agent {
			return true
		}
	}
	return false
}

func pickTargets(names string) ([]sync.Target, error) {
	if names == "all" {
		return sync.Targets, nil
	}
	var out []sync.Target
	for _, name := range strings.Split(names, ",") {
		t, ok := sync.TargetFor(strings.TrimSpace(name))
		if !ok {
			return nil, fmt.Errorf("unknown agent %q (want %s, or all)", name, agentNames())
		}
		out = append(out, t)
	}
	return out, nil
}

func agentNames() string {
	names := make([]string, len(sync.Targets))
	for i, t := range sync.Targets {
		names[i] = t.Agent
	}
	return strings.Join(names, ", ")
}

// writeIfMissing creates path with content unless it already exists.
func writeIfMissing(path, content string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return false, err
	}
	return true, f.Close()
}
