package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"text/tabwriter"

	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/store"
	"github.com/adnair2024/crumbs/internal/tokens"
)

// sessionStats is what one agent session has pulled in, measured against
// loading every crumb up front (one big CLAUDE.md).
type sessionStats struct {
	Session  string
	Found    bool // a log exists for the session
	Resets   int
	Index    int // tokens in the always-on index
	Loaded   []loadedModule
	Modules  int // modules in .crumbs/
	Baseline int // tokens in the index plus every module
}

type loadedModule struct {
	store.Load
	Tokens int
	Gone   bool // loaded, but no longer in .crumbs/
}

// Total is the tokens the session has paid for: the index plus what loaded.
func (s sessionStats) Total() int {
	n := s.Index
	for _, m := range s.Loaded {
		n += m.Tokens
	}
	return n
}

// Saved is the share of the baseline the session didn't load, 0 to 100.
func (s sessionStats) Saved() int {
	if s.Baseline == 0 || s.Total() >= s.Baseline {
		return 0
	}
	return (s.Baseline - s.Total()) * 100 / s.Baseline
}

// collectStats measures a session against the crumbs at root. An empty
// session name means the most recent one.
func collectStats(root, session string) (sessionStats, error) {
	crumbsDir := filepath.Join(root, spec.Dir)
	c, err := spec.Load(crumbsDir)
	if err != nil {
		return sessionStats{}, err
	}
	st := store.New(crumbsDir)
	if session == "" {
		session, _ = st.Latest()
	}
	s := sessionStats{Session: session, Index: tokens.Count(c.Index.Content), Modules: len(c.Modules)}
	s.Baseline = s.Index
	size := map[string]int{}
	for _, m := range c.Modules {
		size[m.Name] = tokens.Count(m.Body)
		s.Baseline += size[m.Name]
	}
	if session == "" {
		return s, nil
	}

	loads, resets, err := st.Current(session)
	if err != nil {
		return s, err
	}
	s.Found = len(loads) > 0 || resets > 0
	s.Resets = resets
	seen := map[string]bool{}
	for _, l := range loads {
		if seen[l.Module] {
			continue
		}
		seen[l.Module] = true
		n, ok := size[l.Module]
		s.Loaded = append(s.Loaded, loadedModule{Load: l, Tokens: n, Gone: !ok})
	}
	return s, nil
}

// runStats prints what a session has loaded. --session picks the session
// (the /crumbs command passes Claude Code's id); without it, or with an
// empty value, the most recent session is shown.
func runStats(dir string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("stats", flag.ContinueOnError)
	fl.SetOutput(stderr)
	session := fl.String("session", "", "agent session id (default: the most recent session)")
	line := fl.Bool("statusline", false, "print one short line for Claude Code's status line, reading its JSON on stdin")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *line {
		return runStatusLine(dir, stdin, stdout)
	}
	if *session == "${CLAUDE_SESSION_ID}" { // left unexpanded by an older Claude Code
		*session = ""
	}

	root, err := spec.Find(dir)
	if err != nil {
		fmt.Fprintf(stderr, "crumbs stats: no %s/ folder here or above; run `crumbs init` first\n", spec.Dir)
		return 1
	}
	s, err := collectStats(root, *session)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs stats:", err)
		return 1
	}
	printStats(stdout, s)
	return 0
}

func printStats(w io.Writer, s sessionStats) {
	title := "crumbs this session"
	if s.Session == "" || !s.Found {
		title = "crumbs: nothing loaded yet this session"
	}
	fmt.Fprintf(w, "%s\n\n", title)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  always\t%s/%s\t~%s tokens\tevery session\n", spec.Dir, spec.IndexFile, tokens.Short(s.Index))
	for _, m := range s.Loaded {
		size := "~" + tokens.Short(m.Tokens) + " tokens"
		if m.Gone {
			size = "(since removed)"
		}
		fmt.Fprintf(tw, "  ✓ loaded\t%s\t%s\t%s\n", m.Module, size, loadReason(m.Load))
	}
	tw.Flush()

	fmt.Fprintf(w, "\n%d of %d modules loaded. ~%s of ~%s tokens, %d%% less than loading every crumb up front.\n",
		len(s.Loaded), s.Modules, tokens.Short(s.Total()), tokens.Short(s.Baseline), s.Saved())
	if s.Resets > 0 {
		fmt.Fprintf(w, "Context was cleared or compacted %d time(s); only loads since the last one count.\n", s.Resets)
	}
	fmt.Fprintln(w, "Token counts are estimates (about 4 characters per token).")
}

func loadReason(l store.Load) string {
	switch l.Rule {
	case "path":
		return fmt.Sprintf("%s matches %s", l.Input, l.Pattern)
	case "trigger":
		return fmt.Sprintf("prompt mentioned %q", l.Pattern)
	case "read":
		return "Claude read the file itself"
	}
	return l.Rule
}
