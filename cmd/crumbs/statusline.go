package main

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/tokens"
)

// statusInput is the part of Claude Code's status line JSON crumbs reads.
type statusInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`
}

// runStatusLine prints one short line for Claude Code's status line, like
// "crumbs 2/6 · ~1.6k of ~2.5k tok". It prints nothing, and still exits 0,
// when the project has no crumbs or the input can't be read, so it can sit
// inside someone's own status line script without breaking it.
func runStatusLine(dir string, stdin io.Reader, stdout io.Writer) int {
	var in statusInput
	_ = json.NewDecoder(stdin).Decode(&in) // no input: fall back to dir
	start := dir
	for _, d := range []string{in.Workspace.ProjectDir, in.Workspace.CurrentDir, in.Cwd} {
		if d != "" {
			start = d
			break
		}
	}
	root, err := spec.Find(start)
	if err != nil {
		return 0
	}
	s, err := collectStats(root, in.SessionID)
	if err != nil {
		return 0
	}
	if in.SessionID == "" {
		s.Loaded = nil // don't show another session's loads as this one's
	}
	fmt.Fprintf(stdout, "crumbs %d/%d · ~%s of ~%s tok\n",
		len(s.Loaded), s.Modules, tokens.Short(s.Total()), tokens.Short(s.Baseline))
	return 0
}
