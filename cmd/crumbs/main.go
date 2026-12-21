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
            --agent claude|codex|all (default claude), --no-hooks
  split     break an existing CLAUDE.md or AGENTS.md into .crumbs/
            --dry-run to preview, --replace to swap in a managed pointer
  why       show which crumbs load for a path or task, and why
            e.g. crumbs why src/auth/login.go "fix oauth"
  stats     show what this agent session loaded and the tokens saved
            --session ID, --statusline (for Claude Code's status line)
  hook      handle an agent hook: load matching crumbs into the session
            --agent claude (installed by init into .claude/settings.json)
  sync      rebuild managed pointer files from .crumbs/
            --agent claude|codex|all to also create them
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
	case "init":
		dir, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, "crumbs:", err)
			return 1
		}
		return runInit(dir, args[1:], stdout, stderr)
	case "stats":
		dir, _ := os.Getwd()
		return runStats(dir, args[1:], os.Stdin, stdout, stderr)
	case "why", "split", "sync":
		dir, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, "crumbs:", err)
			return 1
		}
		switch args[0] {
		case "split":
			return runSplit(dir, args[1:], stdout, stderr)
		case "sync":
			return runSync(dir, args[1:], stdout, stderr)
		}
		return runWhy(dir, args[1:], stdout, stderr)
	case "hook":
		dir, _ := os.Getwd()
		return runHook(dir, args[1:], os.Stdin, stdout, stderr, os.Getenv)
	case "lint", "tui":
		fmt.Fprintf(stderr, "crumbs %s: not implemented yet\n", args[0])
		return 1
	default:
		fmt.Fprintf(stderr, "crumbs: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
