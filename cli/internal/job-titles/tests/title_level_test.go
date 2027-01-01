package jobtitlestests

import (
	"testing"

	jobtitles "github.com/dahl-jar/jobranger/cli/internal/job-titles"
)

func TestShouldInferTitleLevel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ title, level string }{
		{"Junior Tech Lead", ""},
		{"Seniority", ""},
		{"Senior²", ""},
		{"Junior Architect", ""},
		{"ålead", ""},
		{"leadø", ""},
		{"İntern Lead", ""},
		{"ıntern Lead", ""},
		{"Senior Tech Lead", "lead"},
		{"ArKitekt", "lead"},
		{"SENIORINGENIØR", "senior"},
		{"Sr. Developer", "senior"},
		{"Seniorutvikler", "senior"},
		{"ſenior", "senior"},
	} {
		name := "should find no level for "
		if tc.level != "" {
			name = "should infer " + tc.level + " for "
		}
		t.Run(name+tc.title, func(t *testing.T) {
			t.Parallel()

			got, ok := jobtitles.Level(tc.title)

			if got != tc.level || ok != (tc.level != "") {
				t.Fatalf("Level(%q) = (%q, %t), want (%q, %t)", tc.title, got, ok, tc.level, tc.level != "")
			}
		})
	}
}
