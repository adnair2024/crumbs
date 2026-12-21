// Package hooks adapts each agent's lifecycle hook JSON to one internal
// event, and renders the agent's expected reply. crumbs' own logic only
// ever sees Event, so adding an agent means adding an adapter here.
package hooks

// Kind is what happened in the agent session, normalized across agents.
type Kind string

const (
	// SessionStart fires when a session starts, resumes, clears, or
	// compacts. After a clear or compact, earlier context is gone.
	SessionStart Kind = "session_start"
	// Prompt fires when the user submits a prompt.
	Prompt Kind = "prompt"
	// Tool fires before the agent uses a tool on some files.
	Tool Kind = "tool"
	// Other is any event crumbs doesn't act on.
	Other Kind = "other"
)

// Event is one agent hook call, normalized.
type Event struct {
	Agent   string
	Kind    Kind
	Name    string // the agent's own event name, e.g. "PreToolUse"
	Session string
	Cwd     string
	// Tool is the tool name for Tool events, e.g. "Read".
	Tool string
	// Files are the paths the tool touches, as the agent gave them
	// (absolute, or relative to Cwd).
	Files []string
	// Prompt is the user's prompt text for Prompt events.
	Prompt string
	// ContextLost is true when the agent dropped earlier context, so any
	// crumbs loaded before should be loaded again when they match.
	ContextLost bool
}
