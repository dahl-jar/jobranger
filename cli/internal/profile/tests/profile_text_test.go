package profiletests

import (
	"os"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

func TestShouldKeepDatedProfileBytes(t *testing.T) {
	t.Parallel()

	want, err := os.ReadFile(datedText)
	if err != nil {
		t.Fatal(err)
	}

	candidate, err := profile.Load(datedInput)
	if err != nil {
		t.Fatal(err)
	}

	got := candidate.Text()

	if got != string(want) {
		t.Errorf("dated profile = %q, want %q", got, want)
	}
}

func TestShouldFormatProfileYears(t *testing.T) {
	t.Parallel()

	const template = `{
 "summary": "s",
 "professional_years": YEAR,
 "has_master": false,
 "education": [],
 "experience": [],
 "projects": [],
 "languages": [],
 "stack": []
}`
	for _, tc := range []struct {
		name, input, want string
	}{
		{"should write null for infinity", ".inf", "null"},
		{"should preserve negative zero", "-0.0", "-0.0"},
		{"should include a decimal for whole years", "1", "1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			text := strings.Replace(minimalProfile, "1", tc.input, 1)
			path := writeFile(t, "profile.yaml", text)

			candidate, err := profile.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(template, "YEAR", tc.want, 1)

			got := candidate.Text()

			if got != want {
				t.Errorf("profile with %s years = %q, want %q", tc.input, got, want)
			}
		})
	}
}
