package duplicateadstests

import (
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	duplicateads "github.com/dahl-jar/jobranger/cli/internal/duplicate-ads"
)

func TestShouldKeepCitiesApart(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ left, right string }{
		{"Oslo, Oslo, Norway", "Bergen, Vestland, Norway"},
		{"Bergen, Vestland", "Stord, Vestland"},
		{"Greater Oslo Region", "Greater Bergen Region"},
		{"Mo i Rana", "Bø i Telemark"},
		{"Ålesund, Møre og Romsdal", "Molde, Møre og Romsdal"},
		{"Møre, Møre og Romsdal", "Bergen"},
	} {
		t.Run("should separate "+tc.left+" from "+tc.right, func(t *testing.T) {
			t.Parallel()
			items := locatedPair(tc.left, tc.right)

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, "a|b")
		})
	}
}

func TestShouldIgnoreRegionalNames(t *testing.T) {
	t.Parallel()
	for _, region := range []string{"", "Norge", "Noreg", "Norway", "Agder", "Akershus", "Buskerud", "Finnmark", "Innlandet", "Møre og Romsdal", "Nordland", "Rogaland", "Telemark", "Troms", "Trøndelag", "Vestfold", "Vestland", "Østfold", "Viken", "Vestfold og Telemark", "Troms og Finnmark"} {
		t.Run("should group Bodø with "+region, func(t *testing.T) {
			t.Parallel()
			items := locatedPair(region, "Bodø")

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, "ba")
		})
	}
}

func TestShouldCompareCitiesForCopies(t *testing.T) {
	t.Parallel()
	const both = "Bergen municipality, Oslo metropolitan area"
	for _, tc := range []struct{ left, right, want string }{
		{"Oslo, Oslo, Norway", "Greater Oslo Region", "ab"},
		{"Oslo,Bergen", both, "ab"},
		{"Oslo;Bergen", both, "ab"},
		{"Oslo/Bergen", both, "ab"},
		{"Oslo|Bergen", both, "ab"},
		{"Oslo\nBergen", both, "ab"},
		{"Norway", "Oslo", "b|a"},
		{"Oslo", "Oslo, Bergen", "a|b"},
	} {
		t.Run("should group as "+tc.want+" for "+tc.left+" vs "+tc.right, func(t *testing.T) {
			t.Parallel()
			text := strings.Repeat("a", 120)
			items := pair("Dev", "Builder", text, text)
			items[0].Location, items[1].Location = tc.left, tc.right

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, tc.want)
		})
	}
}

func TestShouldGroupKnownCitiesBeforeRegions(t *testing.T) {
	t.Parallel()
	items := []ads.Ad{vacancy("a"), vacancy("b"), vacancy("c")}
	items[0].Location, items[2].Location = "Vestland", "Bergen"

	groups := duplicateads.Groups(items)

	wantGroups(t, groups, "ba|c")
	wantGroups(t, duplicateads.Groups(locatedPair("Vestland", "Norge")), "ab")
}

func locatedPair(left, right string) []ads.Ad {
	items := []ads.Ad{vacancy("a"), vacancy("b")}
	items[0].Location, items[1].Location = left, right
	return items
}
