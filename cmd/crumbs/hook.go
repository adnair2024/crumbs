package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/adnair2024/crumbs/internal/hooks"
	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/store"
)

// runHook handles one agent lifecycle hook call: it reads the event on
// stdin, works out which modules now apply, and replies with the ones the
// session doesn't have yet so the agent gets them without asking.
//
// A hook must never get in the agent's way, so once the agent is known
// every problem is reported on stderr and the exit code is still 0 with
// nothing on stdout.
func runHook(dir string, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	fl := flag.NewFlagSet("hook", flag.ContinueOnError)
	fl.SetOutput(stderr)
	agent := fl.String("agent", "", "agent sending the hook event: claude")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *agent != "claude" {
		fmt.Fprintf(stderr, "crumbs hook: --agent %q isn't supported yet (only claude)\n", *agent)
		return 2
	}

	e, err := hooks.ParseClaude(stdin)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs hook:", err)
		return 0
	}
	context, err := handleHook(dir, e, getenv("CLAUDE_PROJECT_DIR"), time.Now())
	if err != nil {
		fmt.Fprintln(stderr, "crumbs hook:", err)
		return 0
	}
	stdout.Write(hooks.ClaudeOutput(e, context))
	return 0
}

// handleHook does the work for one event and returns the context to add,
// or "" for none.
func handleHook(dir string, e hooks.Event, projectDir string, now time.Time) (string, error) {
	cwd := e.Cwd
	if cwd == "" {
		cwd = dir
	}
	start := projectDir
	if start == "" {
		start = cwd
	}
	root, err := spec.Find(start)
	if err != nil {
		return "", nil // no crumbs in this project: nothing to do
	}
	crumbsDir := filepath.Join(root, spec.Dir)
	st := store.New(crumbsDir)
	rec := store.Record{Time: now.UTC(), Agent: e.Agent, Event: e.Name}

	switch e.Kind {
	case hooks.SessionStart:
		if !e.ContextLost {
			return "", nil
		}
		rec.Reset = true
		return "", st.Append(e.Session, rec)
	case hooks.Prompt, hooks.Tool:
	default:
		return "", nil
	}

	c, err := spec.Load(crumbsDir)
	if err != nil {
		return "", err
	}
	// Parallel tool calls fire hooks at once; hold the session lock from
	// reading what's loaded to recording new loads so each module goes in
	// once.
	unlock, _ := st.Lock(e.Session)
	defer unlock()
	have, err := st.Loaded(e.Session)
	if err != nil {
		return "", err
	}

	var files []string
	for _, f := range e.Files {
		rel, ok := insideRoot(root, cwd, f)
		if !ok {
			continue
		}
		// The agent reading a module itself counts as loading it.
		if name, ok := moduleFile(rel); ok && !have[name] {
			have[name] = true
			rec.Loads = append(rec.Loads, store.Load{Module: name, Rule: "read", Input: rel})
			continue
		}
		files = append(files, rel)
	}

	var fresh []spec.Match
	for _, m := range c.Match(files, e.Prompt) {
		if !have[m.Module.Name] {
			fresh = append(fresh, m)
		}
	}
	for _, m := range fresh {
		input := m.Input
		if m.Rule == spec.RuleTrigger {
			input = "" // don't copy prompts into the log
		}
		rec.Loads = append(rec.Loads, store.Load{
			Module: m.Module.Name, Rule: string(m.Rule), Pattern: m.Pattern, Input: input,
		})
	}
	if len(rec.Loads) == 0 {
		return "", nil
	}
	if err := st.Append(e.Session, rec); err != nil {
		return "", err
	}
	return renderContext(fresh), nil
}

// renderContext writes the matched modules as one context string under
// Claude Code's size cap. Modules that don't fit are named so the agent
// can read them itself.
func renderContext(ms []spec.Match) string {
	if len(ms) == 0 {
		return ""
	}
	var b strings.Builder
	var later []string
	for _, m := range ms {
		file := spec.Dir + "/" + m.Module.Path
		block := fmt.Sprintf("Project context from %s (loaded by crumbs because %s):\n\n%s",
			file, hookReason(m), strings.TrimSpace(m.Module.Body))
		if b.Len() > 0 {
			block = "\n\n---\n\n" + block
		}
		if b.Len()+len(block) > hooks.MaxContext-500 {
			later = append(later, file)
			continue
		}
		b.WriteString(block)
	}
	if len(later) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "These crumbs also match but were too long to include here: %s",
			strings.Join(later, ", "))
	}
	return b.String()
}

func hookReason(m spec.Match) string {
	if m.Rule == spec.RulePath {
		return fmt.Sprintf("%s matches %s", m.Input, m.Pattern)
	}
	return fmt.Sprintf("the prompt mentions %q", m.Pattern)
}

// insideRoot resolves a hook path against cwd and returns it relative to
// the crumbs root, or false if it falls outside the project.
func insideRoot(root, cwd, p string) (string, bool) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// moduleFile reports whether rel is a module file and returns its name.
func moduleFile(rel string) (string, bool) {
	prefix := spec.Dir + "/" + spec.ModulesDir + "/"
	if !strings.HasPrefix(rel, prefix) || !strings.HasSuffix(rel, ".md") {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(rel, prefix), ".md"), true
}
