package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type hookReply struct {
	HookSpecificOutput struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

// callHook runs one Claude Code hook call and returns the added context.
func callHook(t *testing.T, dir, input string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	env := func(string) string { return "" }
	if code := runHook(dir, []string{"--agent", "claude"}, strings.NewReader(input), &out, &errOut, env); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if errOut.Len() > 0 {
		t.Errorf("stderr: %s", errOut.String())
	}
	if out.Len() == 0 {
		return ""
	}
	var r hookReply
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("bad hook reply %q: %v", out.String(), err)
	}
	return r.HookSpecificOutput.AdditionalContext
}

func readEvent(dir, session, file string) string {
	return fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":%q}}`,
		session, dir, file)
}

func TestHookLoadsMatchingModuleOnce(t *testing.T) {
	dir := whyRepo(t)
	file := filepath.Join(dir, "src", "auth", "login.go")

	got := callHook(t, dir, readEvent(dir, "s1", file))
	for _, want := range []string{".crumbs/modules/auth.md", "src/auth/login.go matches src/auth/**", "# Auth\nline"} {
		if !strings.Contains(got, want) {
			t.Errorf("context missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "# DB") {
		t.Error("unrelated module injected")
	}

	if again := callHook(t, dir, readEvent(dir, "s1", file)); again != "" {
		t.Errorf("module injected twice in one session: %q", again)
	}
	if other := callHook(t, dir, readEvent(dir, "s2", file)); other == "" {
		t.Error("a new session didn't get the module")
	}
}

func TestHookParallelCallsLoadOnce(t *testing.T) {
	dir := whyRepo(t)
	file := filepath.Join(dir, "src", "auth", "login.go")
	for round := 0; round < 20; round++ {
		session := fmt.Sprintf("par%d", round)
		results := make(chan string, 6)
		for i := 0; i < cap(results); i++ {
			go func() {
				var out, errOut bytes.Buffer
				env := func(string) string { return "" }
				runHook(dir, []string{"--agent", "claude"}, strings.NewReader(readEvent(dir, session, file)), &out, &errOut, env)
				results <- out.String()
			}()
		}
		loaded := 0
		for i := 0; i < cap(results); i++ {
			if strings.Contains(<-results, "auth.md") {
				loaded++
			}
		}
		if loaded != 1 {
			t.Fatalf("round %d: auth.md injected %d times by parallel calls, want 1", round, loaded)
		}
	}
}

func TestHookPromptTrigger(t *testing.T) {
	dir := whyRepo(t)
	got := callHook(t, dir, `{"session_id":"s1","cwd":"`+dir+`","hook_event_name":"UserPromptSubmit","prompt":"write a migration for users"}`)
	if !strings.Contains(got, "# DB") || !strings.Contains(got, `the prompt mentions "migration"`) {
		t.Errorf("context:\n%s", got)
	}
	log, _ := os.ReadFile(filepath.Join(dir, ".crumbs", ".local", "sessions", "s1.jsonl"))
	if strings.Contains(string(log), "users") {
		t.Errorf("prompt text copied into the log: %s", log)
	}
}

func TestHookReloadsAfterCompact(t *testing.T) {
	dir := whyRepo(t)
	file := filepath.Join(dir, "src", "auth", "login.go")
	callHook(t, dir, readEvent(dir, "s1", file))

	resume := `{"session_id":"s1","cwd":"` + dir + `","hook_event_name":"SessionStart","source":"resume"}`
	if got := callHook(t, dir, resume); got != "" {
		t.Errorf("session start added context: %q", got)
	}
	if got := callHook(t, dir, readEvent(dir, "s1", file)); got != "" {
		t.Error("resume shouldn't reload modules")
	}

	compact := `{"session_id":"s1","cwd":"` + dir + `","hook_event_name":"SessionStart","source":"compact"}`
	callHook(t, dir, compact)
	if got := callHook(t, dir, readEvent(dir, "s1", file)); got == "" {
		t.Error("module not reloaded after compact")
	}
}

func TestHookAgentReadingModuleCountsAsLoaded(t *testing.T) {
	dir := whyRepo(t)
	module := filepath.Join(dir, ".crumbs", "modules", "auth.md")
	if got := callHook(t, dir, readEvent(dir, "s1", module)); got != "" {
		t.Errorf("reading a module injected context: %q", got)
	}
	if got := callHook(t, dir, readEvent(dir, "s1", "src/auth/login.go")); got != "" {
		t.Errorf("module the agent already read was injected: %q", got)
	}
}

func TestHookIgnoresOutsideAndUnknown(t *testing.T) {
	dir := whyRepo(t)
	if got := callHook(t, dir, readEvent(dir, "s1", "/etc/src/auth/x.go")); got != "" {
		t.Errorf("file outside the project matched: %q", got)
	}
	if got := callHook(t, dir, `{"session_id":"s1","cwd":"`+dir+`","hook_event_name":"Stop"}`); got != "" {
		t.Errorf("Stop event added context: %q", got)
	}
	// No .crumbs/ at all: silently nothing.
	empty := t.TempDir()
	if got := callHook(t, empty, readEvent(empty, "s1", "src/auth/x.go")); got != "" {
		t.Errorf("context without crumbs: %q", got)
	}
}

func TestHookUsesProjectDir(t *testing.T) {
	dir := whyRepo(t)
	var out, errOut bytes.Buffer
	env := func(k string) string {
		if k == "CLAUDE_PROJECT_DIR" {
			return dir
		}
		return ""
	}
	in := readEvent(filepath.Join(dir, "src"), "s1", "auth/login.go")
	runHook(t.TempDir(), []string{"--agent", "claude"}, strings.NewReader(in), &out, &errOut, env)
	if !strings.Contains(out.String(), "auth.md") {
		t.Errorf("relative path from a subfolder not resolved: %q %q", out.String(), errOut.String())
	}
}

func TestHookNeverBlocksTheAgent(t *testing.T) {
	dir := whyRepo(t)
	writeTree(t, dir, map[string]string{".crumbs/modules/broken.md": "---\npaths: [\n"})
	var out, errOut bytes.Buffer
	env := func(string) string { return "" }
	code := runHook(dir, []string{"--agent", "claude"}, strings.NewReader(readEvent(dir, "s1", "src/auth/a.go")), &out, &errOut, env)
	if code != 0 || out.Len() != 0 || errOut.Len() == 0 {
		t.Errorf("broken module: exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}

	out.Reset()
	if code := runHook(dir, []string{"--agent", "claude"}, strings.NewReader("garbage"), &out, &errOut, env); code != 0 || out.Len() != 0 {
		t.Errorf("bad input: exit %d, stdout %q", code, out.String())
	}
	if code := runHook(dir, []string{"--agent", "gemini"}, strings.NewReader("{}"), &out, &errOut, env); code != 2 {
		t.Errorf("unsupported agent: exit %d, want 2", code)
	}
}

func TestRenderContextCapsSize(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("rule line\n", 1200) // ~12k chars
	writeTree(t, dir, map[string]string{
		".crumbs/index.md":         "# Map\n",
		".crumbs/modules/big.md":   "---\npaths: [\"src/**\"]\n---\n" + big,
		".crumbs/modules/small.md": "---\npaths: [\"src/**\"]\n---\n# Small\n",
	})
	got := callHook(t, dir, readEvent(dir, "s1", filepath.Join(dir, "src", "a.go")))
	if len(got) > 10000 {
		t.Errorf("context is %d chars, over the cap", len(got))
	}
	if !strings.Contains(got, "# Small") || !strings.Contains(got, "too long to include here: .crumbs/modules/big.md") {
		t.Errorf("context:\n%.300s", got)
	}
}
