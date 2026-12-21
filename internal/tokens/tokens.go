// Package tokens estimates how many tokens a piece of context costs.
//
// This is a stand-in until crumbs ships a real local tokenizer: it counts
// roughly four characters of English or code per token, which is close for
// Claude-family models on Markdown but not exact. Every caller shows the
// result as approximate ("~1.2k"), and swapping in a real tokenizer only
// means changing Count.
package tokens

import (
	"fmt"
	"unicode/utf8"
)

// charsPerToken is the average for English prose and code.
const charsPerToken = 4

// Count returns the estimated token count of text.
func Count(text string) int {
	n := utf8.RuneCountInString(text)
	return (n + charsPerToken - 1) / charsPerToken
}

// Short formats a token count compactly: 950, 1.2k, 12k.
func Short(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 10000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	default:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
}
