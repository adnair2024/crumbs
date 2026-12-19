// Package spec reads the .crumbs/ format: a lean index.md plus module files
// whose YAML frontmatter says when each module should be loaded.
package spec

import (
	"bufio"
	"fmt"
	"strings"
)

// Frontmatter is the metadata at the top of a module file.
type Frontmatter struct {
	// Paths are glob patterns (with ** support) for files the module covers.
	Paths []string
	// Triggers are task keywords that pull the module in.
	Triggers []string
}

const fence = "---"

// ParseFrontmatter splits a module file into its frontmatter and Markdown
// body. A file without a leading "---" fence has empty frontmatter and the
// whole content as its body.
//
// Only the small YAML subset crumbs needs is supported: string lists written
// as block items ("- a") or inline ("[a, b]"), single string values, quoted
// or bare scalars, and "#" comments. Unknown keys are ignored so module files
// can carry extra metadata for other tools.
func ParseFrontmatter(content string) (Frontmatter, string, error) {
	var fm Frontmatter

	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(content, fence+"\n") && content != fence {
		return fm, content, nil
	}

	rest := strings.TrimPrefix(content, fence)
	rest = strings.TrimPrefix(rest, "\n")
	end := closingFence(rest)
	if end < 0 {
		return fm, "", fmt.Errorf("frontmatter: missing closing %q", fence)
	}
	header := rest[:end]
	body := strings.TrimPrefix(rest[end+len(fence):], "\n")

	if err := parseHeader(header, &fm); err != nil {
		return Frontmatter{}, "", err
	}
	return fm, body, nil
}

// closingFence returns the index of the "---" line that ends the header, or
// -1 if there is none.
func closingFence(s string) int {
	offset := 0
	for _, line := range strings.SplitAfter(s, "\n") {
		if strings.TrimRight(line, " \t\n") == fence {
			return offset
		}
		offset += len(line)
	}
	return -1
}

func parseHeader(header string, fm *Frontmatter) error {
	var current *[]string // list the next "- item" lines append to
	scanner := bufio.NewScanner(strings.NewReader(header))
	lineNo := 1 // the opening fence is line 1
	for scanner.Scan() {
		lineNo++
		raw := scanner.Text()
		line := strings.TrimSpace(stripComment(raw))
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "- ") || line == "-" {
			if current == nil {
				return fmt.Errorf("frontmatter line %d: list item without a key", lineNo)
			}
			if v := unquote(strings.TrimSpace(strings.TrimPrefix(line, "-"))); v != "" {
				*current = append(*current, v)
			}
			continue
		}

		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return fmt.Errorf("frontmatter line %d: expected \"key: value\", got %q", lineNo, raw)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		switch key {
		case "paths":
			current = &fm.Paths
		case "triggers":
			current = &fm.Triggers
		default:
			current = new([]string) // unknown key: collect and discard its items
		}

		if value == "" {
			continue
		}
		items, err := parseInline(value)
		if err != nil {
			return fmt.Errorf("frontmatter line %d: %w", lineNo, err)
		}
		*current = append(*current, items...)
	}
	return scanner.Err()
}

// parseInline handles a value written on the same line as its key: either a
// flow list "[a, b]" or a single scalar.
func parseInline(value string) ([]string, error) {
	if !strings.HasPrefix(value, "[") {
		return []string{unquote(value)}, nil
	}
	if !strings.HasSuffix(value, "]") {
		return nil, fmt.Errorf("unterminated list %q", value)
	}
	inner := strings.TrimSpace(value[1 : len(value)-1])
	if inner == "" {
		return nil, nil
	}
	var items []string
	for _, part := range strings.Split(inner, ",") {
		if v := unquote(strings.TrimSpace(part)); v != "" {
			items = append(items, v)
		}
	}
	return items, nil
}

// stripComment removes a trailing "# comment" that is not inside quotes.
func stripComment(line string) string {
	var quote rune
	for i, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return line[:i]
		}
	}
	return line
}

func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
