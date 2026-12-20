package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallClaudeCreatesSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".claude", "settings.json")
	changed, err := InstallClaude(path)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}

	var s struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	raw, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	pre := s.Hooks["PreToolUse"]
	if len(pre) != 1 || !strings.Contains(pre[0].Matcher, "Read") || pre[0].Hooks[0].Command != ClaudeCommand {
		t.Errorf("PreToolUse = %+v", pre)
	}
	if len(s.Hooks["UserPromptSubmit"]) != 1 || s.Hooks["SessionStart"][0].Matcher != "clear|compact" {
		t.Errorf("hooks = %+v", s.Hooks)
	}

	// Installing again changes nothing.
	if changed, err := InstallClaude(path); err != nil || changed {
		t.Errorf("second install: changed=%v err=%v", changed, err)
	}
}

func TestInstallClaudeKeepsExistingSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	existing := `{
  "permissions": {"allow": ["Bash(go test:*)"]},
  "model": "opus",
  "hooks": {
    "PostToolUse": [{"matcher": "Edit", "hooks": [{"type": "command", "command": "gofmt -w ."}]}],
    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "./guard.sh"}]}]
  }
}`
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallClaude(path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	s := string(got)

	for _, want := range []string{`"Bash(go test:*)"`, `"gofmt -w ."`, `"./guard.sh"`, ClaudeCommand} {
		if !strings.Contains(s, want) {
			t.Errorf("settings lost %s:\n%s", want, s)
		}
	}
	if strings.Index(s, `"permissions"`) > strings.Index(s, `"model"`) {
		t.Errorf("key order changed:\n%s", s)
	}
	var parsed struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(got, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Hooks["PreToolUse"]) != 2 {
		t.Errorf("PreToolUse should keep the user's group and add crumbs': %s", parsed.Hooks["PreToolUse"])
	}
}

func TestInstallClaudeRefusesBadSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, bad := range []string{`[1,2]`, `{"hooks": []}`, `{"a": 1} extra`, `{"hooks": {"PreToolUse": {}}}`} {
		os.WriteFile(path, []byte(bad), 0o644)
		if _, err := InstallClaude(path); err == nil {
			t.Errorf("no error for %s", bad)
		}
		got, _ := os.ReadFile(path)
		if string(got) != bad {
			t.Errorf("bad settings rewritten: %s", got)
		}
	}
}
