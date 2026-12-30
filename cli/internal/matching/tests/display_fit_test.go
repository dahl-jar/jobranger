package matchingtests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func TestShouldKeepFitIndependentOfVisibility(t *testing.T) {
	t.Parallel()
	strong := &matching.Match{Status: "strong", Version: "v"}
	for _, tc := range []struct {
		name     string
		match    *matching.Match
		location string
		relocate bool
		hidden   matching.HiddenReason
		fit      matching.Fit
	}{
		{"should show partial fit without a match", nil, "Oslo", false, matching.Other, matching.Partial},
		{"should keep strong fit for an old match", &matching.Match{Status: "strong", Version: "old"}, "Oslo", false, matching.Other, matching.Strong},
		{"should keep strong fit for low code", &matching.Match{Status: "strong", Version: "v", LowCode: true}, "Oslo", false, matching.Other, matching.Strong},
		{"should keep strong fit despite blockers", &matching.Match{Status: "strong", Version: "v", Blockers: []string{"x"}}, "Oslo", false, matching.Other, matching.Strong},
		{"should show partial fit outside search area", strong, "Bergen", false, matching.Place, matching.Partial},
		{"should keep partial fit after relocation", strong, "Bergen", true, "", matching.Partial},
		{"should show unknown matches on request", &matching.Match{Status: "unknown", Version: "v"}, "Oslo", false, matching.Other, matching.OnRequest},
		{"should show unsuitable matches on request", &matching.Match{Status: "unsuitable", Version: "v"}, "Bergen", true, matching.Other, matching.OnRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ad := programmingAd()
			ad.Match, ad.Location = tc.match, tc.location
			targets := config.Targets{Places: []string{"Oslo"}, Relocate: tc.relocate}

			reason := ad.HiddenReason("v", targets)
			fit := ad.Fit(targets)

			if reason != tc.hidden || fit != tc.fit {
				t.Errorf("hidden/fit = %q/%q, want %q/%q", reason, fit, tc.hidden, tc.fit)
			}
		})
	}
}

func TestShouldFindWholePlaceNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, place, location string
		want                  matching.HiddenReason
	}{
		{"should join letters in location", "Ålesund", "A\u030alesund", ""},
		{"should join letters in search", "A\u030alesund", "Ålesund", ""},
		{"should ignore case in place names", "Oslo", "OSLO", ""},
		{"should allow blank locations", "Oslo", " ", ""},
		{"should find a later whole name", "Oslo", "Oslofjord / Oslo", ""},
		{"should reject names followed by an underscore", "Oslo", "Oslo_", matching.Place},
		{"should match sharp s across spacing differences", "Straße Nord", "STRASSE\u001c NORD", ""},
		{"should find an overlapping name", "a-a", "xa-a-a", ""},
		{"should reject empty place without a word", "", "!", matching.Place},
		{"should match blank place at word boundary", " ", "a", ""},
		{"should reject leading punctuation outside a word", "-a", "-a", matching.Place},
		{"should match punctuation before another word", "a-", "a-b", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ad := programmingAd()
			ad.Location = tc.location
			targets := config.Targets{Places: []string{tc.place}}

			got := ad.HiddenReason("v", targets)

			if got != tc.want {
				t.Errorf("hidden = %q, want %q", got, tc.want)
			}
		})
	}
}
