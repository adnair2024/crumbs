package hooks

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestParseClaude(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Event
	}{
		{
			"read",
			`{"session_id":"s1","cwd":"/repo","hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":"/repo/src/auth/login.go","limit":20},"tool_use_id":"t1"}`,
			Event{Agent: "claude", Kind: Tool, Name: "PreToolUse", Session: "s1", Cwd: "/repo", Tool: "Read", Files: []string{"/repo/src/auth/login.go"}},
		},
		{
			"notebook",
			`{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"NotebookEdit","tool_input":{"notebook_path":"nb/a.ipynb"}}`,
			Event{Agent: "claude", Kind: Tool, Name: "PreToolUse", Session: "s1", Tool: "NotebookEdit", Files: []string{"nb/a.ipynb"}},
		},
		{
			"glob",
			`{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"Glob","tool_input":{"pattern":"auth/**/*.go","path":"/repo/src"}}`,
			Event{Agent: "claude", Kind: Tool, Name: "PreToolUse", Session: "s1", Tool: "Glob", Files: []string{"/repo/src/auth"}},
		},
		{
			"grep",
			`{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"Grep","tool_input":{"pattern":"TODO","path":"db"}}`,
			Event{Agent: "claude", Kind: Tool, Name: "PreToolUse", Session: "s1", Tool: "Grep", Files: []string{"db"}},
		},
		{
			"bash touches no files",
			`{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"ls"}}`,
			Event{Agent: "claude", Kind: Tool, Name: "PreToolUse", Session: "s1", Tool: "Bash"},
		},
		{
			"prompt",
			`{"session_id":"s1","hook_event_name":"UserPromptSubmit","prompt":"fix the oauth bug"}`,
			Event{Agent: "claude", Kind: Prompt, Name: "UserPromptSubmit", Session: "s1", Prompt: "fix the oauth bug"},
		},
		{
			"compact",
			`{"session_id":"s1","hook_event_name":"SessionStart","source":"compact"}`,
			Event{Agent: "claude", Kind: SessionStart, Name: "SessionStart", Session: "s1", ContextLost: true},
		},
		{
			"resume keeps context",
			`{"session_id":"s1","hook_event_name":"SessionStart","source":"resume"}`,
			Event{Agent: "claude", Kind: SessionStart, Name: "SessionStart", Session: "s1"},
		},
		{
			"unknown event",
			`{"session_id":"s1","hook_event_name":"Stop"}`,
			Event{Agent: "claude", Kind: Other, Name: "Stop", Session: "s1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseClaude(strings.NewReader(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestParseClaudeBadJSON(t *testing.T) {
	if _, err := ParseClaude(strings.NewReader("not json")); err == nil {
		t.Error("expected an error")
	}
}

func TestLiteralPrefix(t *testing.T) {
	for glob, want := range map[string]string{
		"src/auth/**/*.go": "src/auth",
		"**/*.ts":          "",
		"*.md":             "",
		"docs/intro.md":    "docs/intro.md",
		"":                 "",
	} {
		if got := literalPrefix(glob); got != want {
			t.Errorf("literalPrefix(%q) = %q, want %q", glob, got, want)
		}
	}
}

func TestClaudeOutput(t *testing.T) {
	e := Event{Name: "PreToolUse"}
	if ClaudeOutput(e, "") != nil {
		t.Error("empty context should print nothing")
	}
	var got struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(ClaudeOutput(e, "auth rules"), &got); err != nil {
		t.Fatal(err)
	}
	if got.HookSpecificOutput.HookEventName != "PreToolUse" || got.HookSpecificOutput.AdditionalContext != "auth rules" {
		t.Errorf("got %+v", got)
	}
}
