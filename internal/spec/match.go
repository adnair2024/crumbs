package spec

import (
	"path"
	"strings"
)

// MatchPath reports whether a slash-separated file path matches a glob
// pattern. Patterns follow path.Match for each segment, plus "**", which
// matches zero or more whole segments:
//
//	src/auth/**      src/auth/login.go, src/auth/oauth/google.go
//	**/*_test.go     main_test.go, internal/spec/match_test.go
//	docs/*.md        docs/intro.md, but not docs/api/intro.md
//
// Leading "./" and "/" are ignored on both sides so repo-relative paths from
// different tools compare cleanly. A malformed pattern never matches.
func MatchPath(pattern, name string) bool {
	pattern = normalize(pattern)
	name = normalize(name)
	if pattern == "" || name == "" {
		return false
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			// Collapse repeated ** and try every possible split point.
			for len(pat) > 0 && pat[0] == "**" {
				pat = pat[1:]
			}
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(name); i++ {
				if matchSegments(pat, name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], name[0])
		if err != nil || !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

func normalize(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	p = strings.TrimLeft(p, "/")
	return strings.TrimSuffix(p, "/")
}
