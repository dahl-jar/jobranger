package searchwordstests

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
)

func TestShouldKeepRoleWordsInSync(t *testing.T) {
	t.Parallel()
	contents, err := os.ReadFile("../role_words.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalogue struct {
		Roles map[string]json.RawMessage `json:"roles"`
	}
	if err := json.Unmarshal(contents, &catalogue); err != nil {
		t.Fatal(err)
	}

	roles := jobroles.Roles()
	slices.Sort(roles)

	if actual := slices.Sorted(maps.Keys(catalogue.Roles)); !slices.Equal(actual, roles) {
		t.Fatalf("role keys = %v, want %v", actual, roles)
	}
}

func TestShouldKeepSearchTermsInRoleOrder(t *testing.T) {
	t.Parallel()
	keywords := []string{
		"Software Engineer", "Utvikler", "Systemutvikler", "Developer", "Graduate Software Engineer",
		"Software Engineer Trainee", "Software Engineering Intern", "Sommerjobb utvikler",
		"Game Developer", "Spillutvikler", "Unity Developer", "Graduate Game Developer",
		"Backend Developer", "Backendutvikler", "Java Developer", ".NET Developer", "Graduate Backend Developer", "Backend Intern",
	}

	plan := searchwords.PlanFor(config.Targets{Subfields: []string{"game", "unknown", "backend", "game"}})

	for _, tc := range []struct {
		name         string
		actual, want []string
	}{
		{"should keep LinkedIn keyword order", plan.LinkedInKeywords, keywords},
		{"should keep NAV occupation order", plan.NAVOccupations, []string{"2511", "2512", "2514", "2519", "2513"}},
		{"should keep one Finn occupation", plan.FinnOccupations, []string{"0.23"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if !slices.Equal(tc.actual, tc.want) {
				t.Fatalf("terms = %q, want %q", tc.actual, tc.want)
			}
		})
	}
}

func TestShouldRecognizeDeveloperCategories(t *testing.T) {
	t.Parallel()
	plan := searchwords.PlanFor(config.Targets{})
	for _, tc := range []struct {
		name, level1, level2 string
		want                 bool
	}{
		{"should normalize both levels", " IT ", "Utvikling\t", true},
		{"should reject operations", "it", "drift", false},
		{"should require the first level", "", "utvikling", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			actual := plan.IsDeveloperCategory(tc.level1, tc.level2)

			if actual != tc.want {
				t.Fatalf("category (%q, %q) = %t, want %t", tc.level1, tc.level2, actual, tc.want)
			}
		})
	}
}

func TestShouldSkipExcludedLevels(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		allowed         []string
		skipped, titles map[string]bool
	}{
		{"should skip senior and lead by default", nil, map[string]bool{"senior": true, "lead": true}, nil},
		{"should skip only lead", []string{"junior", "senior"}, map[string]bool{"lead": true}, map[string]bool{"Staff": true, "Senior": false, "Junior Lead": false, "Developer": false}},
		{"should skip only senior", []string{"lead"}, map[string]bool{"senior": true}, map[string]bool{"Lead": false, "Senior": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			plan := searchwords.PlanFor(config.Targets{Limits: config.Limits{Levels: tc.allowed}})

			if !maps.Equal(plan.SkippedLevels, tc.skipped) {
				t.Errorf("skipped levels = %v, want %v", plan.SkippedLevels, tc.skipped)
			}
			for title, want := range tc.titles {
				actual := plan.SkipsTitle(title)

				if actual != want {
					t.Errorf("SkipsTitle(%q) = %t, want %t", title, actual, want)
				}
			}
		})
	}
}
