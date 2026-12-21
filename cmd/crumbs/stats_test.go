package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatsShowsSessionLoads(t *testing.T) {
	dir := whyRepo(t)
	callHook(t, dir, readEvent(dir, "s1", filepath.Join(dir, "src", "auth", "login.go")))
	callHook(t, dir, `{"session_id":"s2","cwd":"`+dir+`","hook_event_name":"UserPromptSubmit","prompt":"write a migration"}`)

	var out, errOut bytes.Buffer
	if code := runStats(dir, []string{"--session", "s1"}, nil, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{"crumbs this session", "✓ loaded", "auth", "src/auth/login.go matches src/auth/**", "1 of 2 modules loaded", "estimates"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "database") {
		t.Errorf("other session's load shown:\n%s", got)
	}

	// No --session (or an unexpanded placeholder) means the latest session.
	for _, args := range [][]string{nil, {"--session", "${CLAUDE_SESSION_ID}"}, {"--session", ""}} {
		out.Reset()
		if code := runStats(dir, args, nil, &out, &errOut); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		if !strings.Contains(out.String(), `prompt mentioned "migration"`) {
			t.Errorf("%v: latest session not shown:\n%s", args, out.String())
		}
	}
}

func TestStatsCountsOnlySinceReset(t *testing.T) {
	dir := whyRepo(t)
	callHook(t, dir, readEvent(dir, "s1", filepath.Join(dir, "src", "auth", "login.go")))
	callHook(t, dir, `{"session_id":"s1","cwd":"`+dir+`","hook_event_name":"SessionStart","source":"compact"}`)

	var out, errOut bytes.Buffer
	runStats(dir, []string{"--session", "s1"}, nil, &out, &errOut)
	if !strings.Contains(out.String(), "0 of 2 modules loaded") || !strings.Contains(out.String(), "compacted 1 time") {
		t.Errorf("reset not reflected:\n%s", out.String())
	}
}

func TestStatsWithoutCrumbs(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runStats(t.TempDir(), nil, nil, &out, &errOut); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}
