package split

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// keepLines is the size at or under which a section stays in the index:
// a few lines of always-on context cost less than a module round trip.
const keepLines = 3

// alwaysOn are heading words that mark context every task needs.
var alwaysOn = []string{
	"overview", "about", "introduction", "summary", "project", "commands",
	"quick start", "quickstart", "getting started", "hard rules", "principles",
}

// Plan is the .crumbs/ layout a split would write.
type Plan struct {
	Index   string
	Modules []Module
	// Kept lists the headings of sections that stayed in the index.
	Kept []string
}

// Module is one file a split would write under .crumbs/modules/.
type Module struct {
	Name     string // file name without .md
	Heading  string
	Paths    []string
	Triggers []string
	Body     string // Markdown, headings promoted so the module stands alone
}

// Split plans how to turn md into an index and modules. Short sections,
// sections about always-on topics (commands, overview, hard rules, ...),
// and sections with no paths or triggers to load them by stay in the
// index; everything else becomes a module. Nothing is lost: every line of
// md ends up in the index or in exactly one module.
func Split(md string, repo *Repo) Plan {
	preamble, sections := Sections(md)
	var p Plan
	var index strings.Builder
	index.WriteString(preamble)

	names := map[string]bool{}
	for _, s := range sections {
		paths := GuessPaths(s.Text, repo)
		triggers := GuessTriggers(s.Heading)
		if staysInIndex(s) || (len(paths) == 0 && len(triggers) == 0) {
			index.WriteString(s.Text)
			p.Kept = append(p.Kept, s.Heading)
			continue
		}
		p.Modules = append(p.Modules, Module{
			Name:     uniqueName(slug(s.Heading), names),
			Heading:  s.Heading,
			Paths:    paths,
			Triggers: triggers,
			Body:     shiftHeadings(s.Text, s.Level-1),
		})
	}

	if len(p.Modules) > 0 {
		text := strings.TrimRight(index.String(), "\n")
		if text != "" {
			text += "\n\n"
		}
		index.Reset()
		index.WriteString(text)
		index.WriteString("## Modules\n\n")
		for _, m := range p.Modules {
			fmt.Fprintf(&index, "- %s: %s\n", m.Name, m.Heading)
		}
	}
	p.Index = index.String()
	return p
}

func staysInIndex(s Section) bool {
	h := strings.ToLower(s.Heading)
	for _, w := range alwaysOn {
		if strings.Contains(h, w) {
			return true
		}
	}
	body := 0
	for _, line := range strings.Split(s.Text, "\n")[1:] {
		if strings.TrimSpace(line) != "" {
			body++
		}
	}
	return body <= keepLines
}

// Render returns the module file: guessed frontmatter, then the body.
func (m Module) Render() string {
	var b strings.Builder
	b.WriteString("---\n# guessed by crumbs split from the section headed\n")
	fmt.Fprintf(&b, "# %q; check these before relying on them\n", m.Heading)
	if len(m.Paths) > 0 {
		b.WriteString("paths:\n")
		for _, p := range m.Paths {
			fmt.Fprintf(&b, "  - %q\n", p)
		}
	}
	if len(m.Triggers) > 0 {
		b.WriteString("triggers:\n")
		for _, t := range m.Triggers {
			fmt.Fprintf(&b, "  - %s\n", t)
		}
	}
	b.WriteString("---\n")
	b.WriteString(m.Body)
	if !strings.HasSuffix(m.Body, "\n") {
		b.WriteString("\n")
	}
	return b.String()
}

// slug turns a heading into a short, file-safe module name.
func slug(heading string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(proseOf(heading)) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "section"
	}
	return s
}

func uniqueName(name string, used map[string]bool) string {
	candidate := name
	for i := 2; used[candidate]; i++ {
		candidate = name + "-" + strconv.Itoa(i)
	}
	used[candidate] = true
	return candidate
}
