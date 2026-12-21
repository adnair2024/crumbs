// Package store keeps local crumbs telemetry under .crumbs/.local/, which
// is gitignored. Each agent session gets one JSONL file recording which
// modules were loaded and why, so the hook can skip modules the agent
// already has and the dashboard can show what each session pulled in.
package store

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Dir is the telemetry folder inside .crumbs/.
const Dir = ".local/sessions"

// Load is one module brought into a session.
type Load struct {
	Module  string `json:"module"`
	Rule    string `json:"rule"`              // "path", "trigger", or "read"
	Pattern string `json:"pattern,omitempty"` // the glob or trigger that matched
	Input   string `json:"input,omitempty"`   // the file or prompt it matched
}

// Record is one line of a session log.
type Record struct {
	Time  time.Time `json:"time"`
	Agent string    `json:"agent"`
	Event string    `json:"event"`
	// Reset marks a point where the agent lost earlier context (a clear or
	// compact); loads before it no longer count.
	Reset bool   `json:"reset,omitempty"`
	Loads []Load `json:"loads,omitempty"`
}

// Store reads and writes session logs for one .crumbs/ folder.
type Store struct {
	crumbs string // path to the .crumbs/ folder
}

// New returns a store for the .crumbs/ folder at dir.
func New(crumbsDir string) *Store { return &Store{crumbs: crumbsDir} }

// path returns the log file for a session. Session ids are used as file
// names only when they are plainly safe; anything else is hashed.
func (s *Store) path(session string) string {
	name := session
	if !safeName(name) {
		sum := sha256.Sum256([]byte(session))
		name = hex.EncodeToString(sum[:8])
	}
	return filepath.Join(s.crumbs, filepath.FromSlash(Dir), name+".jsonl")
}

func safeName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r == '-' || r == '_' || ('0' <= r && r <= '9') || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z')) {
			return false
		}
	}
	return true
}

// Append adds a record to the session's log.
func (s *Store) Append(session string, r Record) error {
	p := s.path(session)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Loaded returns the modules the session already has: everything loaded
// since its last reset. A missing log means nothing is loaded yet.
// Unreadable lines are skipped rather than failing the hook.
func (s *Store) Loaded(session string) (map[string]bool, error) {
	loaded := map[string]bool{}
	f, err := os.Open(s.path(session))
	if errors.Is(err, fs.ErrNotExist) {
		return loaded, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			continue
		}
		if r.Reset {
			loaded = map[string]bool{}
		}
		for _, l := range r.Loads {
			loaded[l.Module] = true
		}
	}
	return loaded, sc.Err()
}
