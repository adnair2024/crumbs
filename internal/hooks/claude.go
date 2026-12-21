package hooks

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
)

// claudeInput is the subset of Claude Code's hook stdin crumbs reads.
// See https://code.claude.com/docs/en/hooks for the full schema.
type claudeInput struct {
	SessionID     string          `json:"session_id"`
	Cwd           string          `json:"cwd"`
	HookEventName string          `json:"hook_event_name"`
	ToolName      string          `json:"tool_name"`
	ToolInput     json.RawMessage `json:"tool_input"`
	Prompt        string          `json:"prompt"`
	Source        string          `json:"source"`
}

// claudeToolInput holds the path-like fields of Claude Code's file tools:
// Read, Edit, Write, and MultiEdit use file_path; NotebookEdit uses
// notebook_path; Glob and Grep use path plus a pattern or glob.
type claudeToolInput struct {
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Path         string `json:"path"`
	Pattern      string `json:"pattern"`
	Glob         string `json:"glob"`
}

// ParseClaude reads one Claude Code hook call from r.
func ParseClaude(r io.Reader) (Event, error) {
	var in claudeInput
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return Event{}, fmt.Errorf("read claude hook input: %w", err)
	}
	e := Event{
		Agent:   "claude",
		Name:    in.HookEventName,
		Session: in.SessionID,
		Cwd:     in.Cwd,
		Kind:    Other,
	}
	switch in.HookEventName {
	case "SessionStart":
		e.Kind = SessionStart
		e.ContextLost = in.Source == "clear" || in.Source == "compact"
	case "UserPromptSubmit":
		e.Kind = Prompt
		e.Prompt = in.Prompt
	case "PreToolUse", "PostToolUse":
		e.Kind = Tool
		e.Tool = in.ToolName
		var ti claudeToolInput
		if len(in.ToolInput) > 0 {
			// Unknown tools may have other shapes; they just touch no files.
			_ = json.Unmarshal(in.ToolInput, &ti)
		}
		e.Files = toolFiles(in.ToolName, ti)
	}
	return e, nil
}

func toolFiles(tool string, ti claudeToolInput) []string {
	var out []string
	add := func(p string) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	switch tool {
	case "Read", "Edit", "Write", "MultiEdit":
		add(ti.FilePath)
	case "NotebookEdit":
		add(ti.NotebookPath)
	case "Glob":
		add(joinPrefix(ti.Path, literalPrefix(ti.Pattern)))
	case "Grep":
		add(joinPrefix(ti.Path, literalPrefix(ti.Glob)))
	}
	return out
}

// literalPrefix returns the folders of a glob before its first wildcard:
// "src/auth/**/*.go" -> "src/auth".
func literalPrefix(glob string) string {
	glob = strings.ReplaceAll(glob, "\\", "/")
	var segs []string
	for _, s := range strings.Split(glob, "/") {
		if strings.ContainsAny(s, "*?[{") {
			break
		}
		segs = append(segs, s)
	}
	if len(segs) == len(strings.Split(glob, "/")) {
		return glob // no wildcard: the glob is a plain path
	}
	return strings.Join(segs, "/")
}

func joinPrefix(dir, prefix string) string {
	switch {
	case prefix == "":
		return dir
	case dir == "" || strings.HasPrefix(prefix, "/"):
		return prefix
	}
	return path.Join(strings.ReplaceAll(dir, "\\", "/"), prefix)
}

// MaxContext is Claude Code's cap on one additionalContext string; longer
// text is moved to a file, which defeats the point of injecting it.
const MaxContext = 10000

// ClaudeOutput renders the hook reply that adds context to the session, or
// nil when there is nothing to add. Claude Code accepts additionalContext
// on PreToolUse, PostToolUse, UserPromptSubmit, and SessionStart.
func ClaudeOutput(e Event, context string) []byte {
	if context == "" {
		return nil
	}
	out := map[string]any{
		"hookSpecificOutput": map[string]string{
			"hookEventName":     e.Name,
			"additionalContext": context,
		},
	}
	b, _ := json.Marshal(out)
	return append(b, '\n')
}
