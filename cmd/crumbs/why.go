package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/adnair2024/crumbs/internal/spec"
)

// runWhy explains which crumbs an agent would load for some files and/or a
// task description, and which rule matched each one. It never runs an agent.
//
// Arguments that look like paths are treated as files; everything else is
// joined into the task text. --task forces every argument to be task text.
func runWhy(dir string, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("why", flag.ContinueOnError)
	fl.SetOutput(stderr)
	allTask := fl.Bool("task", false, "treat every argument as task text, even if it looks like a path")
	fl.Usage = func() {
		fmt.Fprintln(stderr, "usage: crumbs why [--task] <path or task>...")
		fmt.Fprintln(stderr, `example: crumbs why src/auth/login.go "fix the oauth refresh"`)
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() == 0 {
		fl.Usage()
		return 2
	}

	root, err := spec.Find(dir)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs why:", err)
		return 1
	}
	c, err := spec.Load(filepath.Join(root, spec.Dir))
	if err != nil {
		fmt.Fprintln(stderr, "crumbs why:", err)
		return 1
	}

	var files, words []string
	for _, a := range fl.Args() {
		if !*allTask && looksLikePath(dir, a) {
			files = append(files, repoRelative(root, dir, a))
		} else {
			words = append(words, a)
		}
	}
	task := strings.Join(words, " ")
	matches := c.Match(files, task)

	loaded := map[string]spec.Match{}
	for _, m := range matches {
		loaded[m.Module.Name] = m
	}

	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  always\t%s/%s\t%d lines, every session\n", spec.Dir, spec.IndexFile, c.Index.Lines)
	lines := c.Index.Lines
	total := c.Index.Lines
	for _, m := range c.Modules {
		total += m.Lines()
		name := spec.Dir + "/" + m.Path
		hit, ok := loaded[m.Name]
		if !ok {
			fmt.Fprintf(tw, "  · skip\t%s\n", name)
			continue
		}
		lines += m.Lines()
		fmt.Fprintf(tw, "  ✓ load\t%s\t%s\n", name, reason(hit))
	}
	tw.Flush()

	fmt.Fprintln(stdout)
	switch {
	case len(c.Modules) == 0:
		fmt.Fprintln(stdout, "No modules yet, so only the index loads.")
	case len(matches) == 0:
		fmt.Fprintln(stdout, "No module matched. Add a path glob or trigger to the module that should cover this.")
	default:
		fmt.Fprintf(stdout, "%d of %d modules would load (%d of %d lines).\n",
			len(matches), len(c.Modules), lines, total)
	}
	return 0
}

func reason(m spec.Match) string {
	if m.Rule == spec.RulePath {
		return fmt.Sprintf("%s matches %s", m.Input, m.Pattern)
	}
	return fmt.Sprintf("task mentions %q", m.Pattern)
}

// looksLikePath guesses whether a why argument names a file rather than a
// task: it has a slash, exists on disk, or is a single word with an
// extension like "login.go".
func looksLikePath(dir, arg string) bool {
	if _, err := os.Stat(filepath.Join(dir, arg)); err == nil {
		return true
	}
	if strings.ContainsAny(arg, " \t") {
		return false
	}
	if strings.ContainsAny(arg, "/\\") {
		return true
	}
	ext := filepath.Ext(arg)
	return len(ext) > 1 && ext != arg
}

// repoRelative turns a path given relative to dir (or absolute) into a
// slash-separated path relative to the crumbs root, which is what module
// globs are written against. Paths outside the root are returned unchanged.
func repoRelative(root, dir, p string) string {
	abs := p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(dir, p)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}
