package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/split"
	"github.com/adnair2024/crumbs/internal/sync"
)

// runSplit breaks an existing hand-written CLAUDE.md or AGENTS.md into a
// new .crumbs/ folder. It never touches an existing .crumbs/, and it leaves
// the original file alone unless --replace is given.
func runSplit(dir string, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("split", flag.ContinueOnError)
	fl.SetOutput(stderr)
	dryRun := fl.Bool("dry-run", false, "show what would be written, write nothing")
	replace := fl.Bool("replace", false, "after splitting, back up the original to .crumbs/.local/ and replace it with a managed pointer")
	fl.Usage = func() {
		fmt.Fprintln(stderr, "usage: crumbs split [--dry-run] [--replace] [CLAUDE.md|AGENTS.md]")
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() > 1 {
		fl.Usage()
		return 2
	}

	src, err := pickSource(dir, fl.Arg(0))
	if err != nil {
		fmt.Fprintln(stderr, "crumbs split:", err)
		return 1
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs split:", err)
		return 1
	}
	name := filepath.Base(src)
	if sync.IsManaged(raw) {
		fmt.Fprintf(stderr, "crumbs split: %s is already a crumbs pointer; edit .crumbs/ instead\n", name)
		return 1
	}

	root := filepath.Join(dir, spec.Dir)
	if _, err := os.Stat(filepath.Join(root, spec.IndexFile)); err == nil {
		fmt.Fprintf(stderr, "crumbs split: %s/%s already exists; split only builds a new %s/ folder\n",
			spec.Dir, spec.IndexFile, spec.Dir)
		return 1
	}

	repo, err := split.ScanRepo(dir)
	if err != nil {
		fmt.Fprintln(stderr, "crumbs split:", err)
		return 1
	}
	plan := split.Split(string(raw), repo)

	files := []struct{ path, content string }{
		{filepath.Join(root, spec.IndexFile), plan.Index},
		{filepath.Join(root, ".gitignore"), localIgnore},
	}
	for _, m := range plan.Modules {
		files = append(files, struct{ path, content string }{
			filepath.Join(root, spec.ModulesDir, m.Name+".md"), m.Render(),
		})
	}
	// Check everything first so a clash never leaves a half-written folder.
	for _, f := range files {
		if _, err := os.Stat(f.path); err == nil && filepath.Base(f.path) != ".gitignore" {
			rel, _ := filepath.Rel(dir, f.path)
			fmt.Fprintf(stderr, "crumbs split: %s already exists; move it aside and try again\n", filepath.ToSlash(rel))
			return 1
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(stderr, "crumbs split:", err)
			return 1
		}
	}

	printPlan(stdout, name, plan)
	if *dryRun {
		fmt.Fprintln(stdout, "\nDry run: nothing written.")
		if !*replace {
			fmt.Fprintf(stdout, "Run `crumbs split --replace` to write these and swap %s for a managed pointer (the original is kept in %s/.local/).\n", name, spec.Dir)
		}
		return 0
	}

	for _, f := range files {
		created, err := writeIfMissing(f.path, f.content)
		if err != nil {
			fmt.Fprintln(stderr, "crumbs split:", err)
			return 1
		}
		if created {
			rel, _ := filepath.Rel(dir, f.path)
			fmt.Fprintf(stdout, "  + %s\n", filepath.ToSlash(rel))
		}
	}

	if !*replace {
		fmt.Fprintf(stdout, "\n%s is unchanged. Check the guessed paths and triggers, then delete %s and run `crumbs init` to replace it with a managed pointer.\n(Next time, `crumbs split --replace` does both steps and keeps a backup.)\n", name, name)
		return 0
	}
	return replaceSource(dir, src, raw, stdout, stderr)
}

// pickSource finds the file to split: the one named, or CLAUDE.md, then
// AGENTS.md.
func pickSource(dir, named string) (string, error) {
	if named != "" {
		p := named
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		return p, nil
	}
	for _, t := range sync.Targets {
		p := filepath.Join(dir, t.File)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no CLAUDE.md or AGENTS.md here; name the file to split")
}

// replaceSource backs up the original and writes a managed pointer in its
// place, for files crumbs knows how to generate.
func replaceSource(dir, src string, raw []byte, stdout, stderr io.Writer) int {
	name := filepath.Base(src)
	var target sync.Target
	found := false
	for _, t := range sync.Targets {
		if t.File == name && filepath.Dir(src) == dir {
			target, found = t, true
		}
	}
	if !found {
		fmt.Fprintf(stderr, "crumbs split: --replace only works for %s at the repo root; %s was left as is\n",
			targetFiles(), name)
		return 1
	}

	backup := filepath.Join(dir, spec.Dir, ".local", name+".orig")
	created, err := writeIfMissing(backup, string(raw))
	if err != nil || !created {
		fmt.Fprintf(stderr, "crumbs split: couldn't back up %s (%v); it was left as is\n", name, err)
		return 1
	}
	c, err := spec.Load(filepath.Join(dir, spec.Dir))
	if err != nil {
		fmt.Fprintln(stderr, "crumbs split:", err)
		return 1
	}
	if err := os.Remove(src); err != nil {
		fmt.Fprintln(stderr, "crumbs split:", err)
		return 1
	}
	if _, err := sync.Write(dir, target, c); err != nil {
		fmt.Fprintln(stderr, "crumbs split:", err)
		return 1
	}
	rel, _ := filepath.Rel(dir, backup)
	fmt.Fprintf(stdout, "  ~ %s (managed; original saved to %s)\n", name, filepath.ToSlash(rel))
	if target.Agent == "claude" {
		fmt.Fprintln(stdout, "\nRun `crumbs init` to add the Claude Code hooks that load modules as Claude works.")
	}
	return 0
}

func targetFiles() string {
	var names []string
	for _, t := range sync.Targets {
		names = append(names, t.File)
	}
	return strings.Join(names, " and ")
}

func printPlan(w io.Writer, name string, p split.Plan) {
	fmt.Fprintf(w, "Splitting %s into %d module(s); %d section(s) stay in the index.\n\n",
		name, len(p.Modules), len(p.Kept))
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  index.md\t%d lines\t%s\n", lines(p.Index), keptSummary(p.Kept))
	for _, m := range p.Modules {
		fmt.Fprintf(tw, "  modules/%s.md\t%d lines\t%s\n", m.Name, lines(m.Body), loadSummary(m))
	}
	tw.Flush()
	if n := lines(p.Index); n > spec.MaxIndexLines {
		fmt.Fprintf(w, "\nThe index is %d lines, over the %d-line budget; consider moving more into modules.\n",
			n, spec.MaxIndexLines)
	}
}

func keptSummary(kept []string) string {
	if len(kept) == 0 {
		return "preamble only"
	}
	return "keeps " + strings.Join(kept, ", ")
}

func loadSummary(m split.Module) string {
	var parts []string
	if len(m.Paths) > 0 {
		parts = append(parts, "paths "+strings.Join(m.Paths, " "))
	}
	if len(m.Triggers) > 0 {
		parts = append(parts, "triggers "+strings.Join(m.Triggers, " "))
	}
	return strings.Join(parts, "; ")
}

func lines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}
