// Package split turns one large agent instruction file (CLAUDE.md,
// AGENTS.md, ...) into a .crumbs/ layout: a lean index plus modules, with
// each module's paths and triggers guessed from what its section mentions.
package split

import "strings"

// Section is one heading and everything under it, up to the next heading
// at the same or a higher level.
type Section struct {
	Heading string // heading text without the leading #s
	Level   int    // 1 for "#", 2 for "##", ...
	Text    string // the section's Markdown, heading line included
}

// Sections splits Markdown at the shallowest heading level that is used
// more than once, so a document with one "# Title" and several "##" parts
// splits at "##". Text before the first split heading is the preamble.
// Headings inside fenced code blocks are ignored. If no level repeats, the
// whole document is preamble.
func Sections(md string) (preamble string, sections []Section) {
	md = strings.ReplaceAll(strings.TrimPrefix(md, "\ufeff"), "\r\n", "\n")
	lines := strings.SplitAfter(md, "\n")

	type heading struct{ line, level int }
	var heads []heading
	counts := map[int]int{}
	var fence string
	for i, line := range lines {
		if f := fenceMarker(line); f != "" {
			switch {
			case fence == "":
				fence = f
			case strings.HasPrefix(f, fence):
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if lvl, _ := atxHeading(line); lvl > 0 {
			heads = append(heads, heading{i, lvl})
			counts[lvl]++
		}
	}

	split := 0
	for lvl := 1; lvl <= 6; lvl++ {
		if counts[lvl] >= 2 {
			split = lvl
			break
		}
	}
	if split == 0 {
		return md, nil
	}

	start := -1 // first line of the current section
	var cur Section
	flush := func(end int) {
		if start >= 0 {
			cur.Text = strings.Join(lines[start:end], "")
			sections = append(sections, cur)
		}
	}
	for _, h := range heads {
		if h.level != split {
			continue
		}
		if start < 0 {
			preamble = strings.Join(lines[:h.line], "")
		}
		flush(h.line)
		_, text := atxHeading(lines[h.line])
		cur = Section{Heading: text, Level: h.level}
		start = h.line
	}
	flush(len(lines))
	return preamble, sections
}

// atxHeading parses "## Title" lines, returning the level and the title.
// It returns level 0 for anything else.
func atxHeading(line string) (int, string) {
	s := strings.TrimRight(line, "\n")
	trimmed := strings.TrimLeft(s, " ")
	if len(s)-len(trimmed) > 3 {
		return 0, "" // indented code
	}
	lvl := 0
	for lvl < len(trimmed) && trimmed[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl > 6 {
		return 0, ""
	}
	rest := trimmed[lvl:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return 0, "" // "#hashtag", not a heading
	}
	title := strings.TrimSpace(rest)
	title = strings.TrimSpace(strings.TrimRight(title, "#")) // closing #s
	return lvl, title
}

// fenceMarker returns the run of ``` or ~~~ that opens or closes a fenced
// code block on this line, or "" if the line isn't a fence.
func fenceMarker(line string) string {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || len(s) < 3 {
		return ""
	}
	c := s[0]
	if c != '`' && c != '~' {
		return ""
	}
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	if n < 3 {
		return ""
	}
	return s[:n]
}

// shiftHeadings moves every heading in md (outside code fences) up by n
// levels, never above level 1, so a "##" section can stand alone as "#".
func shiftHeadings(md string, n int) string {
	if n <= 0 {
		return md
	}
	lines := strings.SplitAfter(md, "\n")
	var fence string
	for i, line := range lines {
		if f := fenceMarker(line); f != "" {
			switch {
			case fence == "":
				fence = f
			case strings.HasPrefix(f, fence):
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		lvl, _ := atxHeading(line)
		if lvl == 0 {
			continue
		}
		drop := n
		if lvl-drop < 1 {
			drop = lvl - 1
		}
		idx := strings.Index(line, "#")
		lines[i] = line[:idx] + line[idx+drop:]
	}
	return strings.Join(lines, "")
}
