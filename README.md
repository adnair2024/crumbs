# crumbs

Leave your agent a trail, not a wall. A tiny Go CLI + TUI that keeps AI agent context in .crumbs/, loads only what each task needs, and shows the tokens you saved.

## Why

A single `CLAUDE.md` or `AGENTS.md` that holds every rule gets loaded on every turn, whether the task needs it or not. crumbs splits that context into a lean, always-on index and small modules ("breadcrumbs") that are read only when the files or task at hand match them.

Everything stays plain Markdown on disk. crumbs is not a wrapper or a daemon, and your repo still works if you uninstall it (see [Removing crumbs](#removing-crumbs)).

## Install

```sh
go install github.com/adnair2024/crumbs/cmd/crumbs@latest
```

Requires Go 1.24 or newer. Builds are pure Go with no CGo.

`go install` puts the `crumbs` binary in `$(go env GOPATH)/bin`, which is `~/go/bin` unless you changed it (or in `$GOBIN` if that's set). That folder needs to be on your `PATH`, because the Claude Code hooks run `crumbs` by name:

```sh
# fish
fish_add_path ~/go/bin

# bash
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.bashrc

# zsh
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc
```

Open a new terminal, check that `crumbs version` works, and start Claude Code from that terminal so it inherits the same `PATH`.

## Quick start

```sh
cd your-repo
crumbs init                # .crumbs/ plus a managed CLAUDE.md
crumbs init --agent all    # also write AGENTS.md for Codex
```

`init` never overwrites files you wrote, and if your repo already has a hand-written `CLAUDE.md` it stops without writing anything and points you to `crumbs split --replace`. For Claude Code it also adds the crumbs hooks to `.claude/settings.json` and a `/crumbs` command to `.claude/commands/` (skip both with `--no-hooks`).

After editing `.crumbs/`, run `crumbs sync` to rebuild the managed `CLAUDE.md` / `AGENTS.md`.

### Already have a big CLAUDE.md?

Let crumbs break it up for you:

```sh
crumbs split --dry-run     # preview: what stays in the index, what becomes a module
crumbs split --replace     # write .crumbs/, back up CLAUDE.md to .crumbs/.local/, swap in a managed pointer
crumbs init                # add the Claude Code hooks and the /crumbs command
```

`split` cuts the file at its main headings. Short sections and always-on ones (commands, overview, hard rules) stay in `index.md`; the rest become modules. Each module's `paths` come from the files and folders its section mentions (checked against your repo), and its `triggers` come from the heading (everyday words like "check", "fix", or "setup" are skipped, since they'd match almost any prompt). The guesses are marked in each module's frontmatter, so give them a quick look. `split` never touches an existing `.crumbs/` folder. Without `--replace` it leaves `CLAUDE.md` as it is, for you to delete before running `crumbs init`.

### Why did (or didn't) that load?

```sh
crumbs why src/auth/login.go
crumbs why src/auth/login.go "fix the oauth refresh"
crumbs why --task "add a migration"
```

```
  always  .crumbs/index.md          42 lines, every session
  ✓ load  .crumbs/modules/auth.md   src/auth/login.go matches src/auth/**
  · skip  .crumbs/modules/db.md

1 of 2 modules would load (61 of 120 lines).
```

`why` shows which crumbs would load and the glob or trigger that matched, without running an agent.

### What did this session load?

Type `/crumbs` in Claude Code (installed by `init`), or run `crumbs stats` in a terminal:

```
crumbs this session

  always    .crumbs/index.md     ~895 tokens  every session
  ✓ loaded  engine-architecture  ~400 tokens  internal/audit/ssh.go matches internal/audit/**
  ✓ loaded  layout               ~161 tokens  internal/audit/ssh.go matches internal/audit/**
  ✓ loaded  tui                  ~289 tokens  prompt mentioned "tui"

3 of 5 modules loaded. ~1.7k of ~2.0k tokens, 14% less than loading every crumb up front.
Token counts are estimates (about 4 characters per token).
```

Claude Code's own `/usage` can't be extended, so `/crumbs` sits beside it. `crumbs stats` shows the most recent session; pass `--session <id>` for another. Token counts are estimates until crumbs gets a real local tokenizer.

To keep an eye on it without typing anything, add crumbs to Claude Code's status line in `.claude/settings.json` or `~/.claude/settings.json`:

```json
"statusLine": {"type": "command", "command": "crumbs stats --statusline"}
```

That shows a line like `crumbs 3/5 · ~1.7k of ~2.0k tok`. `init` never sets the status line for you. If you already have a status line script, add crumbs to it by passing along the JSON Claude Code sends:

```sh
input=$(cat)
echo "$(echo "$input" | your-existing-status) | $(echo "$input" | crumbs stats --statusline)"
```

It prints nothing outside a crumbs project, so it's safe to leave on everywhere.

### Check that it works

In a repo where you've run `crumbs init`, one short Claude Code session shows whether the hooks are live:

1. Run `/hooks` in Claude Code. You should see `crumbs hook --agent claude` under SessionStart, UserPromptSubmit, and PreToolUse.
2. Ask Claude to read a file that one of your modules' `paths` covers, and ask what project rules it was given for that area. It should quote that module without being told to open it.
3. Type `/crumbs`. The module shows as loaded, with the glob that matched.
4. Ask Claude to read a second file covered by the same module. `/crumbs` still lists it once.
5. Run `/compact`, then read a matching file again. The module loads again, and `/crumbs` says the context was compacted.

If nothing loads, check `crumbs why <that file>` first. If `why` shows a match but the session doesn't, `crumbs` probably isn't on the `PATH` Claude Code was started with. `claude --debug` prints each hook's output and errors.

## The `.crumbs/` format

```
.crumbs/
├── index.md          # always loaded: global rules, commands, one line per module
└── modules/
    ├── auth.md       # loaded only when its paths or triggers match
    └── testing.md
```

Keep `index.md` under about 100 lines. Each module starts with a little frontmatter saying when it applies:

```markdown
---
paths:
  - "src/auth/**"
triggers:
  - oauth
  - session
---
# Auth

How login and sessions work in this repo.
```

- `paths` are globs; `**` matches any number of directories.
- `triggers` are words or phrases matched against the task, ignoring case.

The generated `CLAUDE.md` / `AGENTS.md` holds the index plus a short map of modules and when to read them. It starts with a `managed by crumbs` marker, and crumbs only ever rewrites files carrying that marker.

## Commands

| Command | Status | What it does |
| --- | --- | --- |
| `crumbs init` | ready | Scaffold `.crumbs/`, write managed pointer files, install Claude Code hooks and `/crumbs` |
| `crumbs split` | ready | Break an existing `CLAUDE.md` or `AGENTS.md` into `.crumbs/` |
| `crumbs why <path or task>` | ready | Show which crumbs would load and which rule matched |
| `crumbs sync` | ready | Rebuild managed pointer files after editing `.crumbs/` (`--agent` to create more) |
| `crumbs stats` | ready | Show what a session loaded and the estimated tokens saved (`--statusline` for one line) |
| `crumbs hook --agent claude` | ready | Load matching modules into a Claude Code session as it works |
| `crumbs hook --agent gemini\|codex` | planned | The same for Gemini CLI and Codex CLI |
| `crumbs lint` | planned | Flag oversized, unused, or stale modules |
| `crumbs` / `crumbs tui` | planned | Dashboard: token budget, active focus, health and drift |

## How loading works in Claude Code

The managed `CLAUDE.md` lists every module and when to read it, but an agent can skip that. The hooks `init` installs make it automatic:

- **Before Read, Edit, Write, Glob, or Grep:** if the file matches a module's `paths`, crumbs adds that module to the session.
- **When you send a prompt:** modules whose `triggers` it mentions are added.
- **After `/clear` or compaction:** crumbs forgets what it loaded, so modules come back when they match again.

Each module is added once per session, even when Claude reads several matching files at once, and a module the agent reads itself counts as loaded. A record of what loaded and why is kept in `.crumbs/.local/sessions/` (gitignored, and prompt text is never stored). `crumbs` must be on your `PATH` for the hooks to run (see [Install](#install)). If a hook hits a problem it says so on stderr and gets out of the way; it never blocks Claude.

### Working with a team

`init` writes the hooks to `.claude/settings.json`, which is usually committed. Anyone who opens the repo in Claude Code without `crumbs` on their `PATH` will see a hook error each time Claude reads or edits a file. Nothing is blocked, but it's noisy. Pick one:

- **Everyone installs crumbs.** Add the install line to your contributing notes. The managed `CLAUDE.md` and the modules work for everyone either way.
- **Keep the hooks to yourself.** Run `crumbs init --no-hooks`, then add the hooks to `.claude/settings.local.json`, which Claude Code reads for your sessions only. Make sure that file is in `.gitignore`.

  ```json
  {
    "hooks": {
      "SessionStart": [{"matcher": "clear|compact", "hooks": [{"type": "command", "command": "crumbs hook --agent claude"}]}],
      "UserPromptSubmit": [{"hooks": [{"type": "command", "command": "crumbs hook --agent claude"}]}],
      "PreToolUse": [{"matcher": "Read|Edit|Write|MultiEdit|NotebookEdit|Glob|Grep", "hooks": [{"type": "command", "command": "crumbs hook --agent claude"}]}]
    }
  }
  ```

  Everyone else still gets the index and the module list from `CLAUDE.md`. `--no-hooks` also skips the `/crumbs` command, so use `crumbs stats` in a terminal.

## Removing crumbs

crumbs only adds plain files, so taking it out is a few deletes:

1. Open `.claude/settings.json` (or `.claude/settings.local.json`) and remove the three hook entries that run `crumbs hook --agent claude`. Remove the `statusLine` entry too, if you added crumbs there.
2. Delete `.claude/commands/crumbs.md`.
3. Decide what to keep as `CLAUDE.md`:
   - To go back to your original, copy it back from the backup `split --replace` made: `cp .crumbs/.local/CLAUDE.md.orig CLAUDE.md`. That backup is gitignored, so it only exists on the machine that ran the split.
   - To keep the current one, delete its first line, the `managed by crumbs` comment. It's plain Markdown: the index plus a list of modules. Copy into it anything from `.crumbs/modules/` you still want Claude to see.
4. Delete `.crumbs/` once you've kept what you need.
5. Remove the binary: `rm "$(go env GOPATH)/bin/crumbs"`.

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

See [CLAUDE.md](CLAUDE.md) for the full design.

## License

MIT
