package tokens

import "testing"

func TestCount(t *testing.T) {
	for text, want := range map[string]int{"": 0, "abc": 1, "abcd": 1, "abcde": 2, "ééééé": 2} {
		if got := Count(text); got != want {
			t.Errorf("Count(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestShort(t *testing.T) {
	for n, want := range map[int]string{0: "0", 950: "950", 1000: "1.0k", 1234: "1.2k", 12345: "12k", 12600: "13k"} {
		if got := Short(n); got != want {
			t.Errorf("Short(%d) = %q, want %q", n, got, want)
		}
	}
}
