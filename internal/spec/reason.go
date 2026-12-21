package spec

// Rule says what kind of frontmatter rule pulled a module in.
type Rule string

const (
	RulePath    Rule = "path"    // a file matched one of the module's paths
	RuleTrigger Rule = "trigger" // the task mentioned one of its triggers
)

// Match is one module that should load, and the first rule that matched it.
type Match struct {
	Module Module
	Rule   Rule
	// Pattern is the path glob or trigger word from the module's frontmatter.
	Pattern string
	// Input is the file or task text it matched against.
	Input string
}

// Match returns the modules that apply to the given files and task text, in
// module order. A module appears at most once: path rules are checked
// before triggers, and files in the order given, so the reported reason is
// stable. Empty files and an empty task are ignored.
func (c *Crumbs) Match(files []string, task string) []Match {
	var out []Match
	for _, m := range c.Modules {
		if hit, ok := matchModule(m, files, task); ok {
			out = append(out, hit)
		}
	}
	return out
}

func matchModule(m Module, files []string, task string) (Match, bool) {
	for _, f := range files {
		if p, ok := m.MatchPath(f); ok {
			return Match{Module: m, Rule: RulePath, Pattern: p, Input: f}, true
		}
	}
	if task != "" {
		if t, ok := m.MatchTask(task); ok {
			return Match{Module: m, Rule: RuleTrigger, Pattern: t, Input: task}, true
		}
	}
	return Match{}, false
}
