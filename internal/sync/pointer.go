// Package sync compiles .crumbs/ into the thin pointer files each agent
// reads on startup (CLAUDE.md, AGENTS.md, ...). Rules live once in .crumbs/;
// pointer files are generated and marked as managed so crumbs never
// overwrites a file a person wrote by hand.
package sync

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/adnair2024/crumbs/internal/spec"
)

// Marker is the first line of every pointer file crumbs writes. Its presence
// is what makes a file safe to regenerate.
const Marker = "<!-- managed by crumbs: edit .crumbs/ instead, then run `crumbs sync` -->"

// Target is an agent's always-loaded instruction file.
type Target struct {
	Agent string // short name used on the command line
	File  string // file name at the repo root
}

// Targets lists the pointer files crumbs knows how to write.
var Targets = []Target{
	{Agent: "claude", File: "CLAUDE.md"},
	{Agent: "codex", File: "AGENTS.md"},
}

// TargetFor returns the target for an agent name.
func TargetFor(agent string) (Target, bool) {
	for _, t := range Targets {
		if t.Agent == agent {
			return t, true
		}
	}
	return Target{}, false
}

// ErrUnmanaged means a pointer file exists but wasn't written by crumbs.
var ErrUnmanaged = errors.New("file exists and is not managed by crumbs")

// Render builds a pointer file: the marker, the index, and a short map of
// modules telling the agent when to read each one.
func Render(c *spec.Crumbs) []byte {
	var b bytes.Buffer
	b.WriteString(Marker + "\n\n")
	b.WriteString(strings.TrimRight(c.Index.Content, "\n") + "\n")

	if len(c.Modules) > 0 {
		b.WriteString("\n## Breadcrumbs\n\n")
		b.WriteString("Read a module only when your task matches it.\n\n")
		for _, m := range c.Modules {
			fmt.Fprintf(&b, "- `%s/%s`%s\n", spec.Dir, m.Path, when(m))
		}
	}
	return b.Bytes()
}

func when(m spec.Module) string {
	var parts []string
	if len(m.Paths) > 0 {
		parts = append(parts, "files "+quoteAll(m.Paths))
	}
	if len(m.Triggers) > 0 {
		parts = append(parts, "tasks about "+quoteAll(m.Triggers))
	}
	if len(parts) == 0 {
		return ""
	}
	return ": " + strings.Join(parts, "; ")
}

func quoteAll(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "`" + s + "`"
	}
	return strings.Join(q, ", ")
}

// IsManaged reports whether content starts with the crumbs marker.
func IsManaged(content []byte) bool {
	return bytes.HasPrefix(bytes.TrimPrefix(content, []byte("\ufeff")), []byte(Marker))
}

// Write renders c into root/t.File. It creates the file if missing,
// rewrites it if crumbs manages it, and returns ErrUnmanaged otherwise.
// changed is false when the file already had the same content.
func Write(root string, t Target, c *spec.Crumbs) (changed bool, err error) {
	path := filepath.Join(root, t.File)
	want := Render(c)

	have, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, err
	case !IsManaged(have):
		return false, fmt.Errorf("%s: %w", t.File, ErrUnmanaged)
	case bytes.Equal(have, want):
		return false, nil
	}

	if err := os.WriteFile(path, want, 0o644); err != nil {
		return false, err
	}
	return true, nil
}
