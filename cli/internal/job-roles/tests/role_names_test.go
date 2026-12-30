package jobrolestests

import (
	"slices"
	"testing"

	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
)

func TestShouldKeepSearchChoicesInOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		choices func() []string
		want    []string
	}{
		{"should keep roles in order", jobroles.Roles, []string{"backend", "frontend", "fullstack", "mobile", "data_engineering", "devops_platform", "ml_ai", "embedded", "game"}},
		{"should keep levels in order", jobroles.Levels, []string{"junior", "mid", "senior", "lead", "none"}},
		{"should keep year bands in order", jobroles.YearBands, []string{"0-1", "1-3", "3-6", "6+"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			choices := tc.choices()

			if !slices.Equal(choices, tc.want) {
				t.Fatalf("choices = %q, want %q", choices, tc.want)
			}
			choices[0] = "changed"

			fresh := tc.choices()

			if !slices.Equal(fresh, tc.want) {
				t.Errorf("choices after caller edit = %q, want %q", fresh, tc.want)
			}
		})
	}
}

func TestShouldMapErrorToNoLevel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, label, want string
		known             bool
	}{
		{"should keep junior", "junior", "junior", true},
		{"should keep mid", "mid", "mid", true},
		{"should keep senior", "senior", "senior", true},
		{"should keep lead", "lead", "lead", true},
		{"should keep none", "none", "none", true},
		{"should map error to none", "error", "none", true},
		{"should reject an empty label", "", "", false},
		{"should reject a capitalized senior label", "Senior", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			level, ok := jobroles.LevelOf(tc.label)

			if level != tc.want || ok != tc.known {
				t.Errorf("LevelOf(%q) = %q, %t, want %q, %t", tc.label, level, ok, tc.want, tc.known)
			}
		})
	}
}
