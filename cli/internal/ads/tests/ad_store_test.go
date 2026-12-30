package adstests

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

const (
	storedDay    = "2026-10-09"
	beforeCutoff = "2026-10-09T08:00:00+00:00"
	storedCutoff = "2026-10-09T09:00:00+00:00"
	afterCutoff  = "2026-10-09T10:00:00+00:00"
)

func readCutoff() time.Time {
	return time.Date(2026, time.October, 9, 9, 0, 0, 0, time.UTC)
}

func fillStoredFields(t *testing.T, db *database.Database) {
	t.Helper()
	execute(t, db, `UPDATE ads SET published='2026-10-01', deadline='2026-10-09', description='x', label='mid', summary='S', requires_master=1,
 is_programming_job=0, display_title='G', role_type='backend', technologies='["Go"]', requirements='["B"]', assessment='{}'`)
	execute(t, db, `UPDATE ads SET apply_url='U', apply_status='active', apply_checked_at=?, republished=1,
 closed_at='2026-10-07', first_classified_at='2026-10-09T12:00:00+00:00', assessment_version='v2'`, beforeCutoff)
}

func TestShouldReadEveryStoredField(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	putAd(t, db, "finn:1", storedCutoff)
	fillStoredFields(t, db)
	execute(t, db, "UPDATE ads SET description='', closed_at=?, first_classified_at=?", storedDay, afterCutoff)
	putAd(t, db, "finn:2", storedCutoff)
	execute(t, db, "UPDATE ads SET is_programming_job=1 WHERE id='finn:2'")

	got, err := store.ByID(t.Context(), []string{"finn:2", "finn:1"})
	requireReadSuccess(t, err)
	first := sampleAd("finn:1")
	first.Published = new("2026-10-01")
	first.Deadline = new(storedDay)
	first.Description = new("")
	first.Label = new("mid")
	first.Summary = new("S")
	first.RequiresMaster = true
	first.IsProgrammingJob = new(false)
	first.DisplayTitle = new("G")
	first.RoleType = new("backend")
	first.Technologies = []string{"Go"}
	first.Requirements = []string{"B"}
	first.Assessment = new("{}")
	first.ApplyURL = new("U")
	first.ApplyStatus = new("active")
	first.ApplyCheckedAt = new(beforeCutoff)
	first.Republished = true
	first.FirstSeen = new(storedCutoff)
	first.ClosedAt = new(storedDay)
	first.FirstClassifiedAt = new(afterCutoff)
	first.AssessmentVersion = new("v2")
	second := sampleAd("finn:2")
	second.FirstSeen = new(storedCutoff)
	second.IsProgrammingJob = new(true)
	if want := []ads.Ad{first, second}; !reflect.DeepEqual(got, want) {
		t.Errorf("ByID = %+v, want %+v", got, want)
	}
}

func TestShouldReturnEachKnownAdOnce(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	putAd(t, db, "finn:2", storedCutoff)
	execute(t, db, "UPDATE ads SET active=0")
	putAd(t, db, "finn:10", storedCutoff)

	got, err := store.ByID(t.Context(), []string{"finn:2", "finn:9", "finn:10", "finn:2"})
	requireReadSuccess(t, err)
	want := []ads.Ad{sampleAd("finn:10"), sampleAd("finn:2")}
	for i := range want {
		want[i].FirstSeen = new(storedCutoff)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ByID = %+v, want %+v", got, want)
	}
	empty, err := store.ByID(t.Context(), nil)
	if err != nil || empty != nil {
		t.Errorf("ByID(nil) = %#v, %v, want nil, nil", empty, err)
	}
}

func TestShouldIncludeInactiveIDs(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	putAd(t, db, "finn:1", storedCutoff)
	putAd(t, db, "finn:2", storedCutoff)
	execute(t, db, "UPDATE ads SET active=0 WHERE id='finn:2'")

	got, err := store.KnownIDs(t.Context())
	requireReadSuccess(t, err)
	if want := map[string]bool{"finn:1": true, "finn:2": true}; !maps.Equal(got, want) {
		t.Errorf("KnownIDs = %v, want %v", got, want)
	}
}

func TestShouldListOnlyActiveAds(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	for _, id := range []string{"finn:2", "finn:10", "finn:1"} {
		putAd(t, db, id, storedCutoff)
	}
	fillStoredFields(t, db)
	execute(t, db, "UPDATE ads SET active=0 WHERE id='finn:1'")

	got, err := store.Active(t.Context())
	requireReadSuccess(t, err)
	checkAds(t, store, got, "finn:10", "finn:2")
}

func TestShouldIncludeAdsFirstSeenAtCutoff(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	putAd(t, db, "finn:1", beforeCutoff)
	putAd(t, db, "finn:2", storedCutoff)
	putAd(t, db, "finn:10", afterCutoff)
	fillStoredFields(t, db)
	execute(t, db, "UPDATE ads SET active=0 WHERE id='finn:2'")

	got, err := store.NewSince(t.Context(), readCutoff())
	requireReadSuccess(t, err)
	checkAds(t, store, got, "finn:10", "finn:2")
}

func TestShouldIncludeAdsReportedAtCutoff(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	for _, id := range []string{"finn:1", "finn:2", "finn:10", "finn:3"} {
		putAd(t, db, id, storedCutoff)
	}
	fillStoredFields(t, db)
	execute(t, db, "UPDATE ads SET reported_at=? WHERE id='finn:1'", beforeCutoff)
	execute(t, db, "UPDATE ads SET reported_at=?, active=0 WHERE id='finn:2'", storedCutoff)
	execute(t, db, "UPDATE ads SET reported_at=? WHERE id='finn:10'", afterCutoff)

	got, err := store.ReportedSince(t.Context(), readCutoff())
	requireReadSuccess(t, err)
	checkAds(t, store, got, "finn:10", "finn:2")
}

func TestShouldCompareClosingTextExactly(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	for _, id := range []string{"finn:1", "finn:2", "finn:3"} {
		putAd(t, db, id, storedCutoff)
	}
	execute(t, db, "UPDATE ads SET closed_at=? WHERE id='finn:1'", storedDay)
	execute(t, db, "UPDATE ads SET closed_at=? WHERE id='finn:2'", storedCutoff)

	day, err := store.ClosedSince(t.Context(), storedDay)
	if err != nil || day != 2 {
		t.Errorf("ClosedSince(day) = %d, %v, want 2, nil", day, err)
	}
	instant, err := store.ClosedSince(t.Context(), storedCutoff)
	if err != nil || instant != 1 {
		t.Errorf("ClosedSince(instant) = %d, %v, want 1, nil", instant, err)
	}
}

func TestShouldCountUnclassifiedAdsWithoutDescriptions(t *testing.T) {
	t.Parallel()
	store, db := newStore(t, readCutoff())
	for _, id := range []string{"finn:1", "finn:2", "finn:3", "finn:4"} {
		putAd(t, db, id, storedCutoff)
	}
	execute(t, db, "UPDATE ads SET assessment_version='v1' WHERE id IN ('finn:2','finn:4')")
	execute(t, db, "UPDATE ads SET assessment_version='v2' WHERE id='finn:3'")
	execute(t, db, "UPDATE ads SET active=0 WHERE id='finn:4'")

	got, err := store.CountOutdated(t.Context(), "v2")
	if err != nil || got != 2 {
		t.Errorf("CountOutdated = %d, %v, want 2, nil", got, err)
	}
}

func TestShouldReturnReadErrorsWhenAdsAreMissing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		operation string
		read      func(context.Context, *ads.Store) (any, error)
		zero      any
	}{
		{"read active ads", func(ctx context.Context, store *ads.Store) (any, error) { return store.Active(ctx) }, []ads.Ad(nil)},
		{"read known ad IDs", func(ctx context.Context, store *ads.Store) (any, error) { return store.KnownIDs(ctx) }, map[string]bool(nil)},
		{"count outdated ads", func(ctx context.Context, store *ads.Store) (any, error) { return store.CountOutdated(ctx, "v2") }, int64(0)},
		{"count closed ads", func(ctx context.Context, store *ads.Store) (any, error) { return store.ClosedSince(ctx, storedDay) }, int64(0)},
	}
	for _, tc := range cases {
		t.Run("should report "+tc.operation, func(t *testing.T) {
			t.Parallel()
			store, db := newStore(t, readCutoff())
			execute(t, db, "ALTER TABLE ads RENAME TO absent")

			got, err := tc.read(t.Context(), store)
			if !reflect.DeepEqual(got, tc.zero) {
				t.Errorf("got %#v, want %#v", got, tc.zero)
			}
			const missing = "no such table: ads"
			if cause := errors.Unwrap(err); cause == nil || cause.Error() != missing || err.Error() != tc.operation+": "+missing {
				t.Errorf("got %v, want %s wrapping %q", err, tc.operation, missing)
			}
		})
	}
}

func TestShouldReadFlagsAsSQLiteIntegers(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value any
	}{
		{"false", "false"},
		{"true", "true"},
		{"text one", "1"},
		{"signed prefix", " -2x"},
		{"text fraction", "0.5"},
		{"fraction", 0.5},
		{"above one", 1.5},
		{"blob", []byte("1")},
		{"zero", 0},
		{"one", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, db := newStore(t, readCutoff())
			putAd(t, db, writeID, storedCutoff)
			execute(t, db, "UPDATE ads SET requires_master=?1, is_programming_job=?1, republished=?1", tc.value)
			var want bool
			requireReadSuccess(t, db.QueryRow(t.Context(), "SELECT CAST(? AS INTEGER) != 0", tc.value).Scan(&want))

			got, err := store.ByID(t.Context(), []string{writeID})
			requireReadSuccess(t, err)
			if len(got) != 1 || got[0].RequiresMaster != want || got[0].Republished != want || !reflect.DeepEqual(got[0].IsProgrammingJob, &want) {
				t.Errorf("ByID = %+v, want one ad with all flags %t", got, want)
			}
		})
	}
}
