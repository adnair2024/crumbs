package split

import (
	"reflect"
	"strings"
	"testing"

	"github.com/adnair2024/crumbs/internal/spec"
)

const bigFile = `# My app

Always read this first.

## Commands

- go test ./...

## Auth

Login and sessions live in src/auth/. Tokens are signed with
the key in config/keys.yaml.

Never log tokens.
Rotate keys monthly.
Sessions last a day.
Refresh tokens last a week.

## Database migrations

Migrations live in db/migrations/ and run in order.

- Never edit an applied migration.
- Add a new one instead.
- Name them by date.
- Keep each one small.
- Test the down migration too.

## Notes

Be kind in reviews.
`

func TestSplitPlan(t *testing.T) {
	p := Split(bigFile, nil)

	if got := p.Kept; !reflect.DeepEqual(got, []string{"Commands", "Notes"}) {
		t.Errorf("kept in index = %q", got)
	}
	if len(p.Modules) != 2 {
		t.Fatalf("got %d modules: %+v", len(p.Modules), p.Modules)
	}
	auth, db := p.Modules[0], p.Modules[1]
	if auth.Name != "auth" || db.Name != "database-migrations" {
		t.Errorf("names = %q, %q", auth.Name, db.Name)
	}
	if !reflect.DeepEqual(auth.Paths, []string{"src/auth/**", "config/keys.yaml"}) {
		t.Errorf("auth paths = %q", auth.Paths)
	}
	if !reflect.DeepEqual(db.Triggers, []string{"database", "migrations"}) {
		t.Errorf("db triggers = %q", db.Triggers)
	}
	if !strings.HasPrefix(auth.Body, "# Auth\n") {
		t.Errorf("module heading not promoted: %q", auth.Body)
	}
	for _, want := range []string{"Always read this first.", "## Commands", "## Notes",
		"## Modules", "- auth: Auth", "- database-migrations: Database migrations"} {
		if !strings.Contains(p.Index, want) {
			t.Errorf("index missing %q:\n%s", want, p.Index)
		}
	}
	if strings.Contains(p.Index, "Rotate keys") {
		t.Error("module text left in the index")
	}
}

// Every non-blank line of the original must survive exactly once, give or
// take heading levels.
func TestSplitLosesNothing(t *testing.T) {
	p := Split(bigFile, nil)
	all := p.Index
	for _, m := range p.Modules {
		all += m.Body
	}
	norm := func(s string) string { return strings.TrimLeft(strings.TrimSpace(s), "#") }
	count := map[string]int{}
	for _, line := range strings.Split(all, "\n") {
		count[norm(line)]++
	}
	for _, line := range strings.Split(bigFile, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if count[norm(line)] == 0 {
			t.Errorf("line lost: %q", line)
		}
	}
}

func TestSplitRenderLoadsBack(t *testing.T) {
	for _, m := range Split(bigFile, nil).Modules {
		fm, body, err := spec.ParseFrontmatter(m.Render())
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		if !reflect.DeepEqual(fm.Paths, m.Paths) || !reflect.DeepEqual(fm.Triggers, m.Triggers) {
			t.Errorf("%s frontmatter round trip: %+v vs %+v", m.Name, fm, m)
		}
		if body != m.Body {
			t.Errorf("%s body changed", m.Name)
		}
	}
}

func TestSplitNothingToSplit(t *testing.T) {
	p := Split("# Tiny\n\nOne rule.\n", nil)
	if len(p.Modules) != 0 || p.Index != "# Tiny\n\nOne rule.\n" {
		t.Errorf("plan = %+v", p)
	}
}

func TestSlug(t *testing.T) {
	used := map[string]bool{}
	for heading, want := range map[string]string{
		"TUI guidelines (Playful & Minimalist)": "tui-guidelines-playful-minimalist",
		"`crumbs init`":                         "crumbs-init",
		"Engine (`internal/audit`)":             "engine",
		"日本語":                                   "section",
	} {
		if got := uniqueName(slug(heading), used); got != want {
			t.Errorf("slug(%q) = %q, want %q", heading, got, want)
		}
	}
	if got := uniqueName("section", used); got != "section-2" {
		t.Errorf("duplicate name = %q", got)
	}
}
