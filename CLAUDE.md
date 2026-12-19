# CLAUDE.md — crumbs

## Project Overview

`crumbs` is a lightweight, local-first, zero-bloat CLI tool and TUI dashboard for managing AI agent Markdown context (`.crumbs/`). Instead of stuffing massive static rules into a single `CLAUDE.md` or `AGENTS.md` file on every turn, `crumbs` uses progressive disclosure: a tiny root index and on-demand, path- or task-scoped module files ("breadcrumbs").

It is **not** a CLI wrapper, proxy, or daemon. It relies on plain Markdown files, a thin compiler/sync command, and native agent lifecycle hooks (starting with Claude Code, designed to bridge to Gemini CLI and Codex CLI later).

---

## Core Design Principles

1. **Zero wrapper overhead:** Never force users to run `crumbs claude` or intercept interactive agent sessions. Keep everything readable as plain Markdown on disk so the repo still works cleanly if `crumbs` is uninstalled.
2. **Progressive disclosure first:** Keep always-on context lean (`index.md` under ~50–100 lines). Pull deeper module/skill files only when paths or tasks match.
3. **Single source of truth:** Maintain rules once inside `.crumbs/` and compile thin pointer files (`CLAUDE.md`, `AGENTS.md`, etc.) via `crumbs sync`.
4. **Honest observability:** Measure token savings using a real local tokenizer (not rough character-count guesses) and log events locally.
5. **Playful & minimalist TUI:** The terminal dashboard should feel crisp, light, and a little fun—never like a cramped enterprise observability wall. Use clean whitespace, subtle visual character (matching the `crumbs` / breadcrumb theme), high-contrast indicators, and zero unnecessary clutter.

---

## Tech Stack & Architecture

- **Language:** Pure Go (no CGo, minimal external dependencies).
- **TUI:** Charm's `Bubble Tea` and `Lip Gloss`.
- **Storage:** Local JSONL or SQLite for session/hook telemetry (gitignored by default).
- **Repo structure (planned):**

    cmd/crumbs/       # CLI entrypoint (init, sync, hook, tui, lint)
    internal/
      spec/           # .crumbs/ parser, YAML frontmatter, index validation
      sync/           # Compilers/pointers for CLAUDE.md, AGENTS.md, etc.
      tokens/         # Local tokenizer & baseline-vs-loaded savings math
      hooks/          # Normalized stdin/stdout JSON adapters (claude, gemini, codex)
      store/          # Local telemetry reader/writer (JSONL or SQLite)
      tui/            # Bubble Tea dashboard (playful, minimalist layout)

---

## The `.crumbs/` Format

    .crumbs/
    ├── index.md              # Always-on lean map (< ~50–100 lines): global rules, commands, 1-line module summaries
    └── modules/
        ├── auth.md           # On-demand, scoped markdown with YAML frontmatter
        ├── database.md
        └── testing.md

Each module file uses minimal YAML frontmatter:

    ---
    paths:
      - "src/auth/**"
    triggers:
      - "oauth"
      - "session"
    ---

---

## CLI Commands

- `crumbs init` — Scaffolds `.crumbs/`, writes a tiny generated pointer file (`CLAUDE.md` / `AGENTS.md`), and installs optional hook configs.
- `crumbs sync` — Compiles/updates generated pointer files from `.crumbs/index.md` for target agents so rules are never duplicated by hand.
- `crumbs hook --agent <claude|gemini|codex>` — Reads agent lifecycle hook JSON from `stdin`, logs which static `.md` files were focused/loaded and the token delta vs. baseline, and outputs the agent's expected JSON on `stdout`.
- `crumbs lint` — Flags oversized files, unused modules, and stale rules referencing deleted/renamed paths in git.
- `crumbs` / `crumbs tui` — Opens the interactive dashboard.

---

## Hook & Multi-Agent Architecture

Keep the core logic agent-agnostic. All three target CLIs use native hooks, so each agent only needs a thin input/output adapter under `internal/hooks/`:

- **Claude Code (v1 priority):** Lifecycle hooks + local session transcripts.
- **Gemini CLI (planned):** JSON on `stdin`/`stdout` (`SessionStart`, `BeforeTool`, `AfterTool`, `SessionEnd`).
- **Codex CLI (planned):** Project-scoped `.codex/` hooks + native `AGENTS.md` pointer target.

Adapters normalize events into a single internal struct before writing to `internal/store/`.

---

## Token Savings & Health Rules

- **Baseline:** Exact token count of *all* `.crumbs/**/*.md` files combined.
- **Loaded:** Exact token count of `.crumbs/index.md` plus only the module files read/matched during the session.
- **Saved:** `Baseline - Loaded`, shown as both raw tokens and percentage reduced.
- **Drift checks:** Flag modules referencing missing paths, exceeding a configurable token budget, or remaining unused across recent runs.

---

## TUI Guidelines (Playful & Minimalist)

The TUI is the face of `crumbs`. Treat restraint and charm as first-class requirements:

- **Minimalist layout:** Generous breathing room, clear visual hierarchy, no dense borders or walls of telemetry text. Every element on screen should earn its pixels.
- **Playful tone & visual details:** Lean lightly into the breadcrumb metaphor in headers, empty states, status glyphs, and micro-copy—keeping it tasteful and readable rather than noisy or gimmicky.
- **Three core views/panes:**
  1. **Token Budget (top):** Baseline vs. loaded tokens, total saved (this week/month), and a clean percentage bar.
  2. **Active Focus (middle):** Static `.md` files the agent actually pulled in for the last/current run, their token cost, and *why* they matched (e.g., `auth.md` → `src/auth/**`).
  3. **Health & Drift (bottom):** Compact callouts for oversized, unused, or stale context files.
- **Keyboard-first (Vim-style):** `j`/`k` to navigate, `1`/`2`/`3` to filter or switch views, `s` to trigger sync/lint, `q` to quit.

---

## Coding Conventions

- Prefer simple, readable Go over heavy abstractions.
- Avoid CGo and keep the dependency tree tight.
- Do not silently mutate user-authored files inside `.crumbs/modules/`; only auto-generate pointer files marked as managed by `crumbs`.
- Write tests for token counting, frontmatter parsing, path matching, and each hook adapter's JSON normalization.
- Keep commits focused and small.
