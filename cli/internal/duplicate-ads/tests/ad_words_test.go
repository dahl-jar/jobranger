package duplicateadstests

import (
	"testing"

	duplicateads "github.com/dahl-jar/jobranger/cli/internal/duplicate-ads"
)

func matchName(left, right string, want bool) string {
	if want {
		return "should match " + left + " with " + right
	}
	return "should distinguish " + left + " from " + right
}

func TestShouldMatchCompanyNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		left, right string
		want        bool
	}{
		{"Virksomhetsteknologi, Org One", "Org One", true},
		{"Org One Services", "IT, Org One", true},
		{"Org One avd Bergen", "Org One avd Oslo", true},
		{"Agency AS", "Org One via Agency AS", false},
		{"AS", "AS", false},
		{"IT, AB", "AB", false},
		{"ÅØ", "ÅØ IT", false},
		{"ÅØÆ", "ÅØÆ IT", true},
		{"AB", "AB", true},
		{"Acme via Foo avd X", "Acme", true},
		{"Acme North", "Acme South", false},
	} {
		t.Run(matchName(tc.left, tc.right, tc.want), func(t *testing.T) {
			t.Parallel()

			match := duplicateads.SameCompany(tc.left, tc.right)

			if match != tc.want {
				t.Errorf("match = %t, want %t", match, tc.want)
			}
		})
	}
}

func TestShouldCompareTitleWords(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		left, right string
		want        bool
	}{
		{"Straße-C++", "STRASSE C++", true},
		{"Café", "Cafe\u0301", true},
		{"Cafe\u0301", "Cafe", false},
		{"C#", "C", false},
		{"C++", "C", false},
	} {
		t.Run(matchName(tc.left, tc.right, tc.want), func(t *testing.T) {
			t.Parallel()

			match := duplicateads.SameTitle(tc.left, tc.right)

			if match != tc.want {
				t.Errorf("match = %t, want %t", match, tc.want)
			}
		})
	}
}
