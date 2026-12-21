package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/adnair2024/crumbs/internal/spec"
	"github.com/adnair2024/crumbs/internal/sync"
)

// runSync rebuilds the managed pointer files from .crumbs/. By default it
// refreshes only the pointer files that already exist; --agent also
// creates the named ones. Hand-written files are never touched.
func runSync(dir string, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("sync", flag.ContinueOnError)
	fl.SetOutput(stderr)
	agents := fl.String("agent", "", "also create pointer files for: "+agentNames()+", or all")
	if err := fl.Parse(args); err != nil {
		return 2
	}

	root, err := spec.Find(dir)
	if err != nil {
		fmt.Fprintf(stderr, "crumbs sync: no %s/ folder here or above; run `crumbs init` first\n", spec.Dir)
		return 1
	}
	c, err := spec.Load(filepath.Join(root, spec.Dir))
	if err != nil {
		fmt.Fprintln(stderr, "crumbs sync:", err)
		return 1
	}

	targets := sync.Targets
	create := map[string]bool{}
	if *agents != "" {
		picked, err := pickTargets(*agents)
		if err != nil {
			fmt.Fprintln(stderr, "crumbs sync:", err)
			return 2
		}
		for _, t := range picked {
			create[t.Agent] = true
		}
	}

	code, wrote := 0, 0
	for _, t := range targets {
		path := filepath.Join(root, t.File)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) && !create[t.Agent] {
			continue
		}
		changed, err := sync.Write(root, t, c)
		switch {
		case errors.Is(err, sync.ErrUnmanaged):
			if create[t.Agent] {
				fmt.Fprintf(stderr, "  ! %s is hand-written; left alone (see `crumbs split --replace`)\n", t.File)
				code = 1
			}
			continue
		case err != nil:
			fmt.Fprintln(stderr, "crumbs sync:", err)
			return 1
		case changed:
			fmt.Fprintf(stdout, "  ~ %s rebuilt\n", t.File)
		default:
			fmt.Fprintf(stdout, "  = %s is up to date\n", t.File)
		}
		wrote++
	}
	if wrote == 0 && code == 0 {
		fmt.Fprintln(stderr, "crumbs sync: no managed pointer files to rebuild; run `crumbs init` or pass --agent")
		return 1
	}
	for _, w := range c.Warnings() {
		fmt.Fprintf(stderr, "  ! %s\n", w)
	}
	return code
}
