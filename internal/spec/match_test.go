package spec

import "testing"

func TestMatchPath(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"src/auth/**", "src/auth/login.go", true},
		{"src/auth/**", "src/auth/oauth/google.go", true},
		{"src/auth/**", "src/auth", true},
		{"src/auth/**", "src/authz/login.go", false},
		{"**/*_test.go", "main_test.go", true},
		{"**/*_test.go", "internal/spec/match_test.go", true},
		{"**/*_test.go", "internal/spec/match.go", false},
		{"docs/*.md", "docs/intro.md", true},
		{"docs/*.md", "docs/api/intro.md", false},
		{"src/**/handlers/*.go", "src/handlers/user.go", true},
		{"src/**/handlers/*.go", "src/api/v2/handlers/user.go", true},
		{"src/**/**/x.go", "src/a/x.go", true},
		{"./db/**", "db/migrations/001.sql", true},
		{"db/**", "./db/schema.sql", true},
		{"/Makefile", "Makefile", true},
		{"cmd\\crumbs\\*.go", "cmd/crumbs/main.go", true},
		{"README.md", "readme.md", false},
		{"[", "[", false},
		{"", "anything", false},
		{"**", "", false},
	}
	for _, c := range cases {
		if got := MatchPath(c.pattern, c.name); got != c.want {
			t.Errorf("MatchPath(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}
