package spec

import "testing"

func TestCrumbsMatch(t *testing.T) {
	c, err := LoadFS(sampleFS())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		files []string
		task  string
		want  []string // "module rule pattern"
	}{
		{"nothing", nil, "", nil},
		{"path", []string{"src/auth/login.go"}, "", []string{"auth path src/auth/**"}},
		{"trigger", nil, "Fix the OAuth refresh", []string{"auth trigger oauth"}},
		{"path wins over trigger", []string{"src/auth/x.go"}, "oauth", []string{"auth path src/auth/**"}},
		{"several modules", []string{"README.md", "db/schema.sql"}, "session expiry",
			[]string{"auth trigger session", "backend/database path db/**"}},
		{"no match", []string{"web/app.js"}, "update the logo", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.Match(tt.files, tt.task)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d matches %+v, want %q", len(got), got, tt.want)
			}
			for i, m := range got {
				if s := m.Module.Name + " " + string(m.Rule) + " " + m.Pattern; s != tt.want[i] {
					t.Errorf("match %d = %q, want %q", i, s, tt.want[i])
				}
			}
		})
	}
}
