package split

import (
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/adnair2024/crumbs/internal/spec"
)

// Limits that keep guessed frontmatter short enough to review.
const (
	maxPaths    = 8
	maxTriggers = 4
	maxRepoWalk = 50000
)

// Repo is a snapshot of the files in a repository, used to check whether a
// name mentioned in a section is a real path. The zero value is an empty
// repo, in which only names that clearly look like paths are kept.
type Repo struct {
	files map[string]bool // slash paths relative to the root
	dirs  map[string]bool
	base  map[string][]string // file base name -> paths with that name
}

// skipDirs are never walked: they are huge, generated, or crumbs' own.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, spec.Dir: true,
	"dist": true, "build": true, "target": true, ".venv": true, "__pycache__": true,
}

// ScanRepo lists files under root, skipping VCS, dependency, and build
// folders. It stops quietly after a large number of files.
func ScanRepo(root string) (*Repo, error) {
	r := &Repo{files: map[string]bool{}, dirs: map[string]bool{}, base: map[string][]string{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries just aren't candidates
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return fs.SkipDir
			}
			r.dirs[rel] = true
			return nil
		}
		if len(r.files) >= maxRepoWalk {
			return fs.SkipAll
		}
		r.files[rel] = true
		r.base[d.Name()] = append(r.base[d.Name()], rel)
		return nil
	})
	return r, err
}

func (r *Repo) isFile(p string) bool { return r != nil && r.files[p] }

func (r *Repo) isDir(p string) bool { return r != nil && r.dirs[p] }

// matchesAny reports whether any file in the repo matches the glob.
func (r *Repo) matchesAny(pattern string) bool {
	if r == nil {
		return false
	}
	for f := range r.files {
		if spec.MatchPath(pattern, f) {
			return true
		}
	}
	return false
}

// empty reports whether there is nothing to check guesses against, as when
// splitting a file outside any repo. Guesses then go by shape alone.
func (r *Repo) empty() bool { return r == nil || len(r.files) == 0 }

// withBase returns the files named name anywhere in the repo.
func (r *Repo) withBase(name string) []string {
	if r == nil {
		return nil
	}
	return r.base[name]
}

// GuessPaths finds file and folder names in a section and turns them into
// module path globs:
//
//	src/auth/          -> src/auth/**
//	internal/spec      -> internal/spec/**  (a folder in the repo)
//	internal/x/a.go    -> internal/x/a.go
//	*_test.go          -> **/*_test.go
//	styles.go          -> internal/tui/styles.go  (the one file with that name)
//	util.go            -> **/util.go        (if several files have that name)
//
// When the repo has files, a guess must name something that exists (or be
// a glob matching something), which drops prose like "and/or", Go import paths, and folders
// from planned-layout diagrams. URLs and absolute system paths are always
// skipped. A file already covered by a folder glob is dropped.
func GuessPaths(text string, repo *Repo) []string {
	var out []string
	seen := map[string]bool{}
	for _, tok := range tokens(text) {
		p, ok := toPattern(tok, repo)
		if !ok || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}

	// Drop patterns another pattern already covers.
	var kept []string
	for i, p := range out {
		covered := false
		for j, q := range out {
			if i != j && strings.HasSuffix(q, "/**") && q != p && spec.MatchPath(q, strings.TrimSuffix(p, "/**")) {
				covered = true
				break
			}
		}
		if !covered {
			kept = append(kept, p)
		}
	}
	if len(kept) > maxPaths {
		kept = kept[:maxPaths]
	}
	return kept
}

// tokens splits text into candidate path words.
func tokens(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("`\"'()[]<>{},;|=", r)
	})
}

func toPattern(tok string, repo *Repo) (string, bool) {
	tok = strings.TrimRight(tok, ".:!?")
	if tok == "" || strings.Contains(tok, "://") || strings.Contains(tok, "..") {
		return "", false
	}
	if strings.ContainsAny(tok[:1], "/~$@-#%+") {
		return "", false // absolute, home, variables, flags, mentions
	}
	for _, r := range tok {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./*", r)) {
			return "", false
		}
	}
	for strings.HasPrefix(tok, "./") {
		tok = tok[2:]
	}
	if tok == "" || tok == "*" || tok == "**" || !strings.ContainsFunc(tok, unicode.IsLetter) {
		return "", false
	}
	if isPointerFile(path.Base(tok)) || strings.HasPrefix(tok, spec.Dir) || strings.HasPrefix(tok, ".git/") {
		return "", false
	}

	if !strings.Contains(tok, "/") {
		return bareName(tok, repo)
	}

	dirOnly := strings.HasSuffix(tok, "/")
	clean := strings.TrimSuffix(tok, "/")
	segs := strings.Split(clean, "/")
	for _, s := range segs {
		if s == "" {
			return "", false
		}
	}
	// "github.com/x/y" and "example.org/a" are hosts, not repo folders.
	if strings.Contains(segs[0], ".") && !repo.isDir(segs[0]) && !repo.isFile(clean) {
		return "", false
	}

	switch {
	case strings.Contains(clean, "*"):
		return clean, repo.empty() || repo.matchesAny(clean)
	case repo.isDir(clean):
		return clean + "/**", true
	case repo.isFile(clean):
		return clean, true
	case !repo.empty() && !dirOnly:
		// The repo has files and this isn't one of them: likely prose
		// ("and/or"), an import path ("io/fs"), or a stale reference.
		return "", false
	case dirOnly && !repo.empty():
		return "", false // a folder that doesn't exist, e.g. in a tree diagram
	case dirOnly:
		return clean + "/**", true
	case hasExt(segs[len(segs)-1]):
		return clean, true
	}
	return "", false
}

// bareName handles a name with no slash: a glob with an extension, or a
// file name that exists somewhere in the repo.
func bareName(tok string, repo *Repo) (string, bool) {
	if strings.Contains(tok, "*") {
		p := "**/" + tok
		if hasExt(tok) && (repo.empty() || repo.matchesAny(p)) {
			return p, true
		}
		return "", false
	}
	// A bare folder name ("docs", "build") is too often an ordinary word,
	// so only files count here.
	if repo.isFile(tok) {
		return tok, true
	}
	switch found := repo.withBase(tok); len(found) {
	case 0:
	case 1:
		return found[0], true
	default:
		return "**/" + tok, true
	}
	return "", false
}

func hasExt(name string) bool {
	ext := path.Ext(name)
	if len(ext) < 2 || ext == name || len(ext) > 6 {
		return false
	}
	return strings.ContainsFunc(ext, unicode.IsLetter)
}

func isPointerFile(name string) bool {
	switch name {
	case "CLAUDE.md", "AGENTS.md", "GEMINI.md":
		return true
	}
	return false
}

// stopwords are heading words too generic to be useful triggers.
var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "about": true, "all": true,
	"for": true, "from": true, "how": true, "into": true, "its": true, "the": true,
	"this": true, "that": true, "these": true, "to": true, "use": true, "using": true,
	"with": true, "what": true, "when": true, "where": true, "who": true, "why": true,
	"your": true, "our": true, "you": true, "not": true, "new": true, "add": true,
	"adding": true, "notes": true, "note": true, "guide": true, "guidelines": true,
	"general": true, "misc": true, "other": true, "more": true, "details": true,
	"section": true, "rules": true, "tips": true, "info": true, "stuff": true,
	"work": true, "working": true, "things": true, "first": true, "core": true,
	// Everyday words that show up in almost any prompt ("check the tests",
	// "fix the layout"), so a module triggered by them loads all the time.
	"check": true, "checks": true, "fix": true, "fixes": true, "run": true,
	"make": true, "step": true, "steps": true, "change": true, "changes": true,
	"update": true, "file": true, "files": true, "code": true, "project": true,
	"stack": true, "layout": true, "structure": true, "overview": true,
	"style": true, "setup": true, "usage": true, "help": true, "list": true,
	"conventions": true, "basics": true, "quick": true, "start": true,
}

// proseOf drops `code spans` that hold paths (a "/" or a ".") from a
// heading, keeping it whole if that would leave nothing.
func proseOf(heading string) string {
	parts := strings.Split(heading, "`")
	var b strings.Builder
	for i, part := range parts {
		if i%2 == 1 && strings.ContainsAny(part, "/.") {
			continue
		}
		b.WriteString(part)
	}
	if strings.ContainsFunc(b.String(), func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return b.String()
	}
	return heading
}

// GuessTriggers turns a section heading into task keywords: its distinct,
// non-generic words of three letters or more, lowercased. Code spans like
// "(`internal/audit`)" are paths, not topics, so they are left out unless
// the heading is nothing but code.
func GuessTriggers(heading string) []string {
	heading = proseOf(heading)
	var out []string
	seen := map[string]bool{}
	words := strings.FieldsFunc(strings.ToLower(heading), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_')
	})
	for _, w := range words {
		w = strings.Trim(w, "-_")
		if len(w) < 3 || stopwords[w] || seen[w] || !strings.ContainsFunc(w, unicode.IsLetter) {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) == maxTriggers {
			break
		}
	}
	return out
}
