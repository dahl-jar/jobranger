package databasetests

import (
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func TestShouldCutFractionsAtMicroseconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		nanos int
		want  string
	}{
		{"should omit zero", 0, "2026-10-09T10:00:00+00:00"},
		{"should omit submicroseconds", 999, "2026-10-09T10:00:00+00:00"},
		{"should retain one microsecond", 1000, "2026-10-09T10:00:00.000001+00:00"},
		{"should pad trailing zeros", 120000999, "2026-10-09T10:00:00.120000+00:00"},
		{"should truncate before next second", 999999999, "2026-10-09T10:00:00.999999+00:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			moment := time.Date(2026, time.October, 9, 12, 0, 0, tc.nanos, time.FixedZone("UTC+2", 2*60*60))
			if got := database.FormatTime(moment); got != tc.want {
				t.Errorf("FormatTime(%v) = %q, want %q", moment, got, tc.want)
			}
		})
	}
}

func TestShouldKeepCalendarDay(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, time.January, 1, 0, 15, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	if got := database.FormatDate(day); got != "2026-01-01" {
		t.Errorf("FormatDate(%v) = %q, want 2026-01-01", day, got)
	}
}
