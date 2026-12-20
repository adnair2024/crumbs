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
	base  map[string]bool // file base names
}

// skipDirs are never walked: they are huge, generated, or crumbs' own.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, spec.Dir: true,
	"dist": true, "build": true, "target": true, ".venv": true, "__pycache__": true,
}

// ScanRepo lists files under root, skipping VCS, dependency, and build
// folders. It stops quietly after a large number of files.
func ScanRepo(root string) (*Repo, error) {
	r := &Repo{files: map[string]bool{}, dirs: map[string]bool{}, base: map[string]bool{}}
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
		r.base[d.Name()] = true
		return nil
	})
	return r, err
}

func (r *Repo) isFile(p string) bool { return r != nil && r.files[p] }

func (r *Repo) isDir(p string) bool { return r != nil && r.dirs[p] }

func (r *Repo) hasBase(name string) bool { return r != nil && r.base[name] }

// GuessPaths finds file and folder names in a section and turns them into
// module path globs:
//
//	src/auth/          -> src/auth/**
//	internal/spec      -> internal/spec/**  (if it is a folder in the repo)
//	internal/x/a.go    -> internal/x/a.go
//	*_test.go          -> **/*_test.go
//	styles.go          -> **/styles.go      (if some file has that name)
//
// URLs, absolute system paths, module import paths, and prose like
// "and/or" are skipped. A file already covered by a folder glob is dropped.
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
		return clean, true
	case dirOnly || repo.isDir(clean):
		return clean + "/**", true
	case repo.isFile(clean) || hasExt(segs[len(segs)-1]):
		return clean, true
	}
	return "", false // "and/or", "io/fs", "text/plain": prose or imports
}

// bareName handles a name with no slash: a glob with an extension, or a
// file name that exists somewhere in the repo.
func bareName(tok string, repo *Repo) (string, bool) {
	if strings.Contains(tok, "*") {
		if hasExt(tok) {
			return "**/" + tok, true
		}
		return "", false
	}
	switch {
	case repo.isDir(tok):
		return tok + "/**", true
	case repo.isFile(tok):
		return tok, true
	case repo.hasBase(tok):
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
}

// GuessTriggers turns a section heading into task keywords: its distinct,
// non-generic words of three letters or more, lowercased.
func GuessTriggers(heading string) []string {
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
