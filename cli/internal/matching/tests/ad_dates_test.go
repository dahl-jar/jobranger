package matchingtests

import (
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func TestShouldReadCalendarDates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		text *string
		want time.Time
	}{
		{"should reject a missing date", nil, time.Time{}},
		{"should reject an empty date", new(""), time.Time{}},
		{"should reject year zero", new("0000-01-01"), time.Time{}},
		{"should reject leap day in a common year", new("2025-02-29"), time.Time{}},
		{"should reject a leading space", new(" 2026-10-19"), time.Time{}},
		{"should reject uneven date widths", new("2026-1-019"), time.Time{}},
		{"should accept a leap day", new("2024-02-29"), time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"should read the date from a timestamp", new("2026-10-19T12:00:00Z"), time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := matching.ParseDate(tc.text)

			if got != tc.want || ok == tc.want.IsZero() {
				t.Errorf("date = %v, %t, want %v, %t", got, ok, tc.want, !tc.want.IsZero())
			}
		})
	}
}

func TestShouldKeepNinetyDayOldAds(t *testing.T) {
	t.Parallel()
	today := time.Date(2027, 1, 18, 23, 0, 0, 0, time.UTC)
	local := time.Date(2027, 1, 18, 23, 0, 0, 0, time.FixedZone("west", -2*3600))
	for _, tc := range []struct {
		name      string
		published *string
		today     time.Time
		stale     bool
	}{
		{"should hide an ad older than ninety days", new("2026-10-19"), today, true},
		{"should hide an old timestamp", new("2026-10-19T00:00:00+00:00"), today, true},
		{"should keep a ninety day old ad", new("2026-10-20"), today, false},
		{"should keep an ad on the local cutoff", new("2026-10-20"), local, false},
		{"should keep a future ad", new("2027-01-19"), today, false},
		{"should keep an undated ad", nil, today, false},
		{"should keep an ad with an invalid date", new("bad"), today, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ad := matching.RatedAd{
				Published: tc.published,
			}

			got := ad.IsStale(tc.today)

			if got != tc.stale {
				t.Errorf("stale = %t, want %t", got, tc.stale)
			}
		})
	}
}
