package spec

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseFrontmatterBlockLists(t *testing.T) {
	src := `---
paths:
  - "src/auth/**"
  - src/session.go
triggers:
  - oauth
  - 'session'
---
# Auth

Use the token helper.
`
	fm, body, err := ParseFrontmatter(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"src/auth/**", "src/session.go"}; !reflect.DeepEqual(fm.Paths, want) {
		t.Errorf("Paths = %q, want %q", fm.Paths, want)
	}
	if want := []string{"oauth", "session"}; !reflect.DeepEqual(fm.Triggers, want) {
		t.Errorf("Triggers = %q, want %q", fm.Triggers, want)
	}
	if !strings.HasPrefix(body, "# Auth\n") {
		t.Errorf("body = %q", body)
	}
}

func TestParseFrontmatterInlineValues(t *testing.T) {
	src := "---\npaths: [\"db/**\", migrations/*.sql]\ntriggers: schema # one keyword\n---\nbody\n"
	fm, body, err := ParseFrontmatter(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"db/**", "migrations/*.sql"}; !reflect.DeepEqual(fm.Paths, want) {
		t.Errorf("Paths = %q, want %q", fm.Paths, want)
	}
	if want := []string{"schema"}; !reflect.DeepEqual(fm.Triggers, want) {
		t.Errorf("Triggers = %q, want %q", fm.Triggers, want)
	}
	if body != "body\n" {
		t.Errorf("body = %q", body)
	}
}

func TestParseFrontmatterIgnoresUnknownKeys(t *testing.T) {
	src := "---\nowner: ashwin\ntags:\n  - misc\npaths:\n  - api/**\n---\n"
	fm, _, err := ParseFrontmatter(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"api/**"}; !reflect.DeepEqual(fm.Paths, want) {
		t.Errorf("Paths = %q, want %q", fm.Paths, want)
	}
	if len(fm.Triggers) != 0 {
		t.Errorf("Triggers = %q, want none", fm.Triggers)
	}
}

func TestParseFrontmatterNone(t *testing.T) {
	src := "# Just markdown\n\n---\nnot frontmatter\n"
	fm, body, err := ParseFrontmatter(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(fm.Paths)+len(fm.Triggers) != 0 {
		t.Errorf("unexpected frontmatter %+v", fm)
	}
	if body != src {
		t.Errorf("body changed: %q", body)
	}
}

func TestParseFrontmatterCRLF(t *testing.T) {
	src := "---\r\ntriggers:\r\n  - deploy\r\n---\r\nbody\r\n"
	fm, body, err := ParseFrontmatter(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"deploy"}; !reflect.DeepEqual(fm.Triggers, want) {
		t.Errorf("Triggers = %q, want %q", fm.Triggers, want)
	}
	if body != "body\n" {
		t.Errorf("body = %q", body)
	}
}

func TestParseFrontmatterErrors(t *testing.T) {
	cases := map[string]string{
		"unclosed":        "---\npaths:\n  - a\n",
		"orphan item":     "---\n- a\n---\n",
		"not key value":   "---\njust words\n---\n",
		"unterminated []": "---\npaths: [a, b\n---\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := ParseFrontmatter(src); err == nil {
				t.Errorf("expected an error for %q", src)
			}
		})
	}
}
