// Command crumbs manages progressive-disclosure context for AI coding agents.
//
// Context lives as plain Markdown in a .crumbs/ folder: a lean index.md that
// is always loaded, and module files that are pulled in only when the paths
// or task at hand match them.
package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.1.0-dev"

const usage = `crumbs - leave your agent a trail, not a wall

Usage:
  crumbs <command> [flags]

Commands:
  init      scaffold .crumbs/ and a managed pointer file
  sync      rebuild pointer files from .crumbs/index.md   (planned)
  hook      log agent lifecycle hook events              (planned)
  lint      flag oversized, unused, or stale crumbs      (planned)
  tui       open the dashboard                           (planned)
  version   print the version
  help      show this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run dispatches a subcommand and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return 0
	}

	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "crumbs %s\n", version)
		return 0
	case "sync", "hook", "lint", "tui":
		fmt.Fprintf(stderr, "crumbs %s: not implemented yet\n", args[0])
		return 1
	default:
		fmt.Fprintf(stderr, "crumbs: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
