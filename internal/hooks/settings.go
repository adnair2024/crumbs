package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ClaudeCommand is the command crumbs installs as a Claude Code hook.
const ClaudeCommand = "crumbs hook --agent claude"

// claudeHooks are the hook groups crumbs needs, by Claude Code event:
// file tools (to load modules by path), prompts (by trigger), and session
// starts after a clear or compact (to allow reloading).
var claudeHooks = []struct{ event, matcher string }{
	{"SessionStart", "clear|compact"},
	{"UserPromptSubmit", ""},
	{"PreToolUse", "Read|Edit|Write|MultiEdit|NotebookEdit|Glob|Grep"},
}

// InstallClaude adds crumbs' hooks to the Claude Code settings file at
// path, creating it if needed. Events that already run a "crumbs hook"
// command are left alone, and so is everything else in the file: other
// keys keep their order and values (whitespace is normalized). changed is
// false when nothing needed adding.
func InstallClaude(path string) (changed bool, err error) {
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	settings, err := parseObject(raw)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	hooksRaw, _ := settings.get("hooks")
	hooks, err := parseObject(hooksRaw)
	if err != nil {
		return false, fmt.Errorf("%s: \"hooks\": %w", path, err)
	}

	for _, h := range claudeHooks {
		groupsRaw, _ := hooks.get(h.event)
		var groups []json.RawMessage
		if len(bytes.TrimSpace(groupsRaw)) > 0 {
			if err := json.Unmarshal(groupsRaw, &groups); err != nil {
				return false, fmt.Errorf("%s: hooks.%s should be a list: %w", path, h.event, err)
			}
		}
		if hasCrumbs(groups) {
			continue
		}
		groups = append(groups, crumbsGroup(h.matcher))
		b, err := json.Marshal(groups)
		if err != nil {
			return false, err
		}
		hooks.set(h.event, b)
		changed = true
	}
	if !changed {
		return false, nil
	}

	settings.set("hooks", hooks.marshal())
	var out bytes.Buffer
	if err := json.Indent(&out, settings.marshal(), "", "  "); err != nil {
		return false, err
	}
	out.WriteByte('\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, out.Bytes(), 0o644)
}

type hookGroup struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

func crumbsGroup(matcher string) json.RawMessage {
	g := hookGroup{Matcher: matcher, Hooks: []hookCommand{{Type: "command", Command: ClaudeCommand}}}
	b, _ := json.Marshal(g)
	return b
}

func hasCrumbs(groups []json.RawMessage) bool {
	for _, g := range groups {
		var group struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		}
		if json.Unmarshal(g, &group) != nil {
			continue
		}
		for _, h := range group.Hooks {
			if strings.Contains(h.Command, "crumbs hook") {
				return true
			}
		}
	}
	return false
}

// object is a JSON object that remembers its key order, so rewriting a
// settings file doesn't shuffle keys a person arranged by hand.
type object []member

type member struct {
	key   string
	value json.RawMessage
}

// parseObject reads a JSON object. Empty input is an empty object.
func parseObject(data []byte) (object, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return object{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var o object
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		o = append(o, member{key, v})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("unexpected data after the JSON object")
	}
	return o, nil
}

func (o object) get(key string) (json.RawMessage, bool) {
	for _, m := range o {
		if m.key == key {
			return m.value, true
		}
	}
	return nil, false
}

func (o *object) set(key string, v json.RawMessage) {
	for i, m := range *o {
		if m.key == key {
			(*o)[i].value = v
			return
		}
	}
	*o = append(*o, member{key, v})
}

func (o object) marshal() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(m.key)
		b.Write(k)
		b.WriteByte(':')
		b.Write(m.value)
	}
	b.WriteByte('}')
	return b.Bytes()
}

// ClaudeSlashCommand is the /crumbs command crumbs installs in
// .claude/commands/. It runs `crumbs stats` for the current session before
// the prompt reaches Claude, so Claude only has to show the result.
const ClaudeSlashCommand = `---
description: Show which crumbs loaded this session and the tokens they cost
allowed-tools: Bash(crumbs stats:*)
disable-model-invocation: true
---
<!-- installed by crumbs init; safe to edit or delete -->

!` + "`crumbs stats --session \"${CLAUDE_SESSION_ID}\"`" + `

Show the crumbs stats above to the user exactly as printed, inside a code
block, with no commentary.
`

// HasStatusLine reports whether the Claude Code settings file at path
// already sets a status line. A missing or unreadable file has none.
func HasStatusLine(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	settings, err := parseObject(raw)
	if err != nil {
		return false
	}
	_, ok := settings.get("statusLine")
	return ok
}
