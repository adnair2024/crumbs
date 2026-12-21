package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadedTracksResets(t *testing.T) {
	s := New(t.TempDir())
	now := time.Now()

	got, err := s.Loaded("abc")
	if err != nil || len(got) != 0 {
		t.Fatalf("new session: %v, %v", got, err)
	}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Append("abc", Record{Time: now, Agent: "claude", Event: "PreToolUse",
		Loads: []Load{{Module: "auth", Rule: "path", Pattern: "src/auth/**", Input: "src/auth/a.go"}}}))
	must(s.Append("abc", Record{Time: now, Agent: "claude", Event: "UserPromptSubmit",
		Loads: []Load{{Module: "db", Rule: "trigger", Pattern: "migration"}}}))

	got, _ = s.Loaded("abc")
	if !got["auth"] || !got["db"] || len(got) != 2 {
		t.Errorf("loaded = %v, want auth and db", got)
	}
	if other, _ := s.Loaded("other"); len(other) != 0 {
		t.Errorf("sessions leak into each other: %v", other)
	}

	must(s.Append("abc", Record{Time: now, Event: "SessionStart", Reset: true}))
	must(s.Append("abc", Record{Time: now, Loads: []Load{{Module: "db", Rule: "trigger"}}}))
	got, _ = s.Loaded("abc")
	if got["auth"] || !got["db"] {
		t.Errorf("after reset loaded = %v, want only db", got)
	}
}

func TestLoadedSkipsBadLines(t *testing.T) {
	s := New(t.TempDir())
	if err := s.Append("abc", Record{Loads: []Load{{Module: "auth"}}}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(s.path("abc"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("{broken\n")
	f.Close()
	got, err := s.Loaded("abc")
	if err != nil || !got["auth"] {
		t.Errorf("loaded = %v, %v", got, err)
	}
}

func TestPathKeepsSessionIdsInside(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	for _, id := range []string{"../../etc/passwd", "a/b", "", strings.Repeat("x", 500)} {
		p := s.path(id)
		if filepath.Dir(p) != filepath.Join(root, ".local", "sessions") {
			t.Errorf("session %q mapped outside the store: %s", id, p)
		}
	}
	if got := filepath.Base(s.path("0f3c-a_9")); got != "0f3c-a_9.jsonl" {
		t.Errorf("safe id renamed: %s", got)
	}
}

func TestLockExcludes(t *testing.T) {
	s := New(t.TempDir())
	release, ok := s.Lock("abc")
	if !ok {
		t.Fatal("first lock failed")
	}
	// A second taker waits, then gives up without the lock.
	start := time.Now()
	if _, ok := s.Lock("abc"); ok {
		t.Fatal("lock taken twice")
	}
	if time.Since(start) < lockWait {
		t.Errorf("gave up after %v, want at least %v", time.Since(start), lockWait)
	}
	// Other sessions aren't blocked.
	if rel, ok := s.Lock("other"); !ok {
		t.Error("other session blocked")
	} else {
		rel()
	}
	release()
	if rel, ok := s.Lock("abc"); !ok {
		t.Error("lock not released")
	} else {
		rel()
	}
}

func TestLockBreaksStaleLock(t *testing.T) {
	s := New(t.TempDir())
	p := s.path("abc") + ".lock"
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	rel, ok := s.Lock("abc")
	if !ok {
		t.Fatal("stale lock not broken")
	}
	rel()
}

func TestCurrentAndLatest(t *testing.T) {
	s := New(t.TempDir())
	if _, ok := s.Latest(); ok {
		t.Error("Latest found a session in an empty store")
	}
	now := time.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Append("old", Record{Time: now, Loads: []Load{{Module: "a"}}}))
	must(s.Append("new", Record{Time: now, Loads: []Load{{Module: "a", Rule: "path"}}}))
	must(s.Append("new", Record{Time: now, Reset: true}))
	must(s.Append("new", Record{Time: now, Loads: []Load{{Module: "b", Rule: "trigger"}, {Module: "c", Rule: "read"}}}))
	past := now.Add(-time.Hour)
	must(os.Chtimes(s.path("old"), past, past))

	if got, ok := s.Latest(); !ok || got != "new" {
		t.Errorf("Latest = %q, %v; want new", got, ok)
	}
	loads, resets, err := s.Current("new")
	must(err)
	if resets != 1 || len(loads) != 2 || loads[0].Module != "b" || loads[1].Module != "c" {
		t.Errorf("Current = %+v, resets %d", loads, resets)
	}
}
