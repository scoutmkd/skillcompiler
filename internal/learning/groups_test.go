package learning

import (
	"fmt"
	"testing"

	"github.com/scoutmkd/skillcompiler/internal/taxonomy"
)

// Audit finding G-09: a new proposal's alternative groups never merge with a
// kept group unless they name one of its members again.
func TestSeparateGroups(t *testing.T) {
	groups := func(rs []Requirement) string {
		out := ""
		for _, r := range rs {
			out += fmt.Sprintf("%s:%d:%s ", r.Name, r.AltGroup, r.Importance)
		}
		return out
	}
	javaKept := want(java, "Java", Must, 0, 2, 1) // the developer kept Java in group 1

	cases := []struct {
		name           string
		proposed, kept []Requirement
		want           string
	}{
		{"unrelated group moves off the kept number",
			[]Requirement{want(sql, "SQL", Must, 0, 2, 1), want(python, "Python", Must, 0, 2, 1)},
			[]Requirement{javaKept},
			"SQL:2:must Python:2:must "},
		{"a group naming a kept member stays with it",
			[]Requirement{want(java, "Java", Must, 0, 2, 3), want(golang, "Golang", Must, 0, 2, 3)},
			[]Requirement{javaKept},
			"Java:1:must Golang:1:must "},
		{"a free number is kept",
			[]Requirement{want(sql, "SQL", Must, 0, 2, 4), want(python, "Python", Must, 0, 2, 4)},
			[]Requirement{javaKept},
			"SQL:4:must Python:4:must "},
		{"nothing kept changes nothing",
			[]Requirement{want(sql, "SQL", Must, 0, 2, 1), want(python, "Python", Must, 0, 2, 1), want(docker, "Docker", Nice, 0, 1, 0)},
			nil,
			"SQL:1:must Python:1:must Docker:0:nice "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := groups(SeparateGroups(tc.proposed, tc.kept)); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}

	t.Run("no free number leaves the decision to the developer", func(t *testing.T) {
		var kept []Requirement
		for n := 1; n <= MaxAltGroup; n++ {
			kept = append(kept, want(taxonomy.ID(fmt.Sprintf("x:kept-%d", n)), "Kept", Must, 0, 1, n))
		}
		got := groups(SeparateGroups([]Requirement{want(sql, "SQL", Must, 0, 2, 1), want(python, "Python", Must, 0, 2, 1)}, kept))
		if got != "SQL:0:unconfirmed Python:0:unconfirmed " {
			t.Errorf("got %s", got)
		}
	})
}
