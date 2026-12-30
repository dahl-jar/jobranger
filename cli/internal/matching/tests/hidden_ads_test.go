package matchingtests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

type recordedChoice struct {
	Hidden     matching.HiddenReason `json:"hidden"`
	Reportable bool                  `json:"reportable"`
	Fit        matching.Fit          `json:"display_fit"`
}

func recordedAds(t *testing.T) map[string]ads.Ad {
	t.Helper()
	var rows map[string]expectedAd
	readFixture(t, answerGolden+"Classify/classifications.json", &rows)
	result := make(map[string]ads.Ad, len(rows))
	for id, row := range rows {
		result[id] = ads.Ad{
			ID: id, Location: "Oslo", Label: row.Label, Summary: row.Summary,
			RequiresMaster: row.RequiresMaster, IsProgrammingJob: row.IsProgrammingJob, DisplayTitle: row.DisplayTitle,
			RoleType: row.RoleType, Technologies: row.Technologies, Requirements: row.Requirements, Assessment: row.Assessment,
		}
	}
	return result
}

func TestShouldMatchRecordedAdChoices(t *testing.T) {
	t.Parallel()
	group := recordedAds(t)
	var choices map[string]map[string]recordedChoice
	readFixture(t, answerGolden+"Rules/rules.json", &choices)
	if len(group) != 34 || len(choices) != 34 {
		t.Fatalf("got %d ads and %d rules, want 34 each", len(group), len(choices))
	}
	searches := map[string]config.Targets{
		"narrow": {Subfields: jobroles.Roles(), Relocate: true, Limits: juniorLimits()},
		"wide":   {Subfields: []string{"backend"}, Places: []string{"Oslo"}, Limits: config.Limits{Levels: []string{"junior", "senior"}, Years: []string{"0-1", "6+"}}},
	}
	for id, stored := range group {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			ad := matching.Rate(stored)

			for name, targets := range searches {
				t.Run("should match the "+name+" search", func(t *testing.T) {
					t.Parallel()
					want, ok := choices[id][name]
					if !ok {
						t.Fatalf("missing choice for %s/%s", id, name)
					}

					reason := ad.HiddenReason(answerVersion, targets)

					got := recordedChoice{reason, reason == "", ad.Fit(targets)}
					if got != want {
						t.Errorf("choice = %+v, want %+v", got, want)
					}
				})
			}
		})
	}
}

func programmingAd() matching.RatedAd {
	return matching.RatedAd{
		RoleType: new("general_software"), IsProgrammingJob: new(true), Location: "Oslo",
		Match: &matching.Match{Status: "strong", Version: "v"},
	}
}

func TestShouldHideByFirstFailedLimit(t *testing.T) {
	t.Parallel()
	targets := config.Targets{Places: []string{"Oslo"}, Subfields: []string{""}, Limits: config.Limits{Levels: []string{"junior", "mid"}, Years: []string{"0-1"}, HideMasters: true}}
	for _, tc := range []struct {
		name              string
		programming       *bool
		role              *string
		label             string
		years             float64
		master            bool
		location, version string
		want              matching.HiddenReason
	}{
		{"should hide an unclassified job as other", nil, nil, "error", 2, true, "Bergen", "old", matching.Other},
		{"should hide a nonprogramming job as other", new(false), nil, "error", 2, true, "Bergen", "old", matching.Other},
		{"should hide a missing role before level", new(true), nil, "error", 2, true, "Bergen", "old", matching.Role},
		{"should hide an empty role before level", new(true), new(""), "error", 2, true, "Bergen", "old", matching.Role},
		{"should hide by level before years", new(true), new("general_software"), "error", 2, true, "Bergen", "old", matching.Senior},
		{"should hide by years before degree", new(true), new("general_software"), "junior", 2, true, "Bergen", "old", matching.Years},
		{"should hide by degree before location", new(true), new("general_software"), "junior", 1, true, "Bergen", "old", matching.Masters},
		{"should hide by location before version", new(true), new("general_software"), "junior", 1, false, "Bergen", "old", matching.Place},
		{"should hide an old version as other", new(true), new("general_software"), "junior", 1, false, "Oslo", "old", matching.Other},
		{"should show a matching job", new(true), new("general_software"), "junior", 1, false, "Oslo", "v", ""},
		{"should show an unknown level", new(true), new("general_software"), "other", 1, false, "Oslo", "v", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ad := programmingAd()
			ad.IsProgrammingJob, ad.RoleType, ad.Label = tc.programming, tc.role, &tc.label
			ad.RequiresMaster, ad.Location = tc.master, tc.location
			ad.Match.Version, ad.Match.RequiredYears = tc.version, &tc.years

			got := ad.HiddenReason("v", targets)

			if got != tc.want {
				t.Errorf("hidden = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldIncludeUpperBandEdges(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, band string
		years      float64
	}{
		{"should include one year in the first band", "0-1", 1},
		{"should include just over one year in the second band", "1-3", 1.01},
		{"should include three years in the second band", "1-3", 3},
		{"should include just over three years in the third band", "3-6", 3.01},
		{"should include six years in the third band", "3-6", 6},
		{"should include just over six years in the last band", "6+", 6.01},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ad := programmingAd()
			ad.Match.RequiredYears = &tc.years
			targets := config.Targets{Limits: config.Limits{Years: []string{tc.band}}}

			got := ad.HiddenReason("v", targets)

			if got != "" {
				t.Errorf("%v years in %s hidden by %q", tc.years, tc.band, got)
			}
		})
	}
}
