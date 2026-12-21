package split

import (
	"strings"
	"testing"
)

const sample = "# Project\n\nIntro line.\n\n## Commands\n\nmake test\n\n" +
	"## Auth\n\nLogin lives in `src/auth/`.\n\n### Tokens\n\nRefresh daily.\n\n" +
	"```sh\n## not a heading\n```\n\n## Database\n\nSee db/schema.sql.\n"

func TestSections(t *testing.T) {
	pre, secs := Sections(sample)
	if pre != "# Project\n\nIntro line.\n\n" {
		t.Errorf("preamble = %q", pre)
	}
	var heads []string
	for _, s := range secs {
		heads = append(heads, s.Heading)
	}
	if got := strings.Join(heads, "|"); got != "Commands|Auth|Database" {
		t.Fatalf("headings = %q", got)
	}
	if !strings.Contains(secs[1].Text, "### Tokens") || !strings.Contains(secs[1].Text, "## not a heading") {
		t.Errorf("subsection or fenced text lost from Auth:\n%s", secs[1].Text)
	}

	// Splitting must not lose or reorder anything.
	var b strings.Builder
	b.WriteString(pre)
	for _, s := range secs {
		b.WriteString(s.Text)
	}
	if b.String() != sample {
		t.Errorf("round trip changed the document:\n%s", b.String())
	}
}

func TestSectionsNothingToSplit(t *testing.T) {
	for _, md := range []string{"", "just text\n", "# Only one\n\nbody\n"} {
		pre, secs := Sections(md)
		if pre != md || secs != nil {
			t.Errorf("Sections(%q) = %q, %d sections", md, pre, len(secs))
		}
	}
}

func TestSectionsSplitsAtRepeatedTopLevel(t *testing.T) {
	_, secs := Sections("# A\n\n## a1\n\n# B\n\n## b1\n")
	if len(secs) != 2 || secs[0].Heading != "A" || secs[1].Heading != "B" {
		t.Errorf("got %+v", secs)
	}
}

func TestAtxHeading(t *testing.T) {
	for line, want := range map[string]string{
		"## Hello\n":       "2 Hello",
		"#   Spaced  ##\n": "1 Spaced",
		"#hashtag\n":       "0 ",
		"    # code\n":     "0 ",
		"####### seven\n":  "0 ",
		"###\n":            "3 ",
	} {
		lvl, text := atxHeading(line)
		if got := string(rune('0'+lvl)) + " " + text; got != want {
			t.Errorf("atxHeading(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestShiftHeadings(t *testing.T) {
	in := "## Auth\n\n### Tokens\n\n```\n## code\n```\n"
	want := "# Auth\n\n## Tokens\n\n```\n## code\n```\n"
	if got := shiftHeadings(in, 1); got != want {
		t.Errorf("shiftHeadings = %q, want %q", got, want)
	}
}
