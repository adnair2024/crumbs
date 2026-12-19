# crumbs

Leave your agent a trail, not a wall. A tiny Go CLI + TUI that keeps AI agent context in .crumbs/, loads only what each task needs, and shows the tokens you saved.

## Why

A single `CLAUDE.md` or `AGENTS.md` that holds every rule gets loaded on every turn, whether the task needs it or not. crumbs splits that context into a lean, always-on index and small modules ("breadcrumbs") that are read only when the files or task at hand match them.

Everything stays plain Markdown on disk. crumbs is not a wrapper or a daemon, and your repo still works if you uninstall it.

## Install

```sh
go install github.com/adnair2024/crumbs/cmd/crumbs@latest
```

Requires Go 1.24 or newer. Builds are pure Go with no CGo.

## Quick start

```sh
cd your-repo
crumbs init                # .crumbs/ plus a managed CLAUDE.md
crumbs init --agent all    # also write AGENTS.md for Codex
```

`init` never overwrites files you wrote. If you already have a hand-written `CLAUDE.md`, move its rules into `.crumbs/index.md`, delete it, and run `init` again.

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
| `crumbs init` | ready | Scaffold `.crumbs/` and write managed pointer files |
| `crumbs sync` | planned | Rebuild pointer files after editing `.crumbs/` |
| `crumbs lint` | planned | Flag oversized, unused, or stale modules |
| `crumbs hook --agent <name>` | planned | Log which crumbs an agent loaded and the tokens saved |
| `crumbs` / `crumbs tui` | planned | Dashboard: token budget, active focus, health and drift |

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

See [CLAUDE.md](CLAUDE.md) for the full design.

## License

MIT
