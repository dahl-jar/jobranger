package adstests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func queueStore(t *testing.T, ids ...string) (*ads.Store, *database.Database) {
	t.Helper()
	store, db := newStore(t, readCutoff())
	for _, id := range ids {
		putAd(t, db, id, storedCutoff)
	}
	execute(t, db, `UPDATE ads SET published='2026-10-01', summary='S', display_title='G', technologies='["Go"]',
 requirements='["B"]', assessment='{}', closed_at='2026-10-07', first_classified_at='2026-10-09T12:00:00+00:00', republished=1`)
	return store, db
}

func TestShouldStopAfterThreeDescriptionAttempts(t *testing.T) {
	t.Parallel()
	store, db := queueStore(t, "finn:2", "finn:10", "finn:3", "finn:4", "finn:5", "finn:6")
	execute(t, db, `UPDATE ads SET deadline='2026-10-09', requires_master=1, is_programming_job=0, role_type='backend', apply_url='U', apply_status='active', apply_checked_at='2026-10-09T08:00:00+00:00', assessment_version='v2'`)
	execute(t, db, `UPDATE ads SET description_attempts=2 WHERE id='finn:2'`)
	execute(t, db, `UPDATE ads SET label='junior' WHERE id='finn:10'`)
	execute(t, db, `UPDATE ads SET description_attempts=3 WHERE id='finn:3'`)
	execute(t, db, `UPDATE ads SET active=0 WHERE id='finn:4'`)
	execute(t, db, `UPDATE ads SET description='' WHERE id='finn:5'`)
	execute(t, db, `UPDATE ads SET label='senior' WHERE id='finn:6'`)

	filtered, err := store.PendingDescriptions(t.Context(), []string{"senior"})
	requireReadSuccess(t, err)
	checkAds(t, store, filtered, "finn:10", "finn:2")

	all, err := store.PendingDescriptions(t.Context(), nil)
	requireReadSuccess(t, err)
	checkAds(t, store, all, "finn:10", "finn:2", "finn:6")
}

func linkTargets(hideMasters bool, levels []string) config.Targets {
	return config.Targets{Subfields: []string{"backend"}, Limits: config.Limits{Levels: levels, HideMasters: hideMasters}}
}

const linkDefaultsSQL = `UPDATE ads SET description='', is_programming_job=1, role_type='general_software', assessment_version='v2'`

func missingLinks(t *testing.T) *ads.Store {
	t.Helper()
	store, db := queueStore(t, "finn:1", "finn:2", "finn:3", "finn:4", "finn:5", "finn:6", "finn:7", "finn:8", "finn:9", "finn:10", "finn:11", "finn:12", "finn:13", "finn:14", "nav:15")
	execute(t, db, linkDefaultsSQL)
	execute(t, db, `UPDATE ads SET deadline='2026-10-09', apply_checked_at='2026-10-09T07:00:00+00:00'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T08:00:00+00:00' WHERE id='finn:1'`)
	execute(t, db, `UPDATE ads SET role_type='backend', label='junior', description_attempts=2 WHERE id='finn:2'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T10:00:00+00:00', label='error' WHERE id='finn:3'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T11:00:00+00:00', requires_master=1 WHERE id='finn:4'`)
	execute(t, db, `UPDATE ads SET active=0 WHERE id='finn:5'`)
	execute(t, db, `UPDATE ads SET description_attempts=3 WHERE id='finn:6'`)
	execute(t, db, `UPDATE ads SET apply_url='U' WHERE id='finn:7'`)
	execute(t, db, `UPDATE ads SET apply_status='' WHERE id='finn:8'`)
	execute(t, db, `UPDATE ads SET description=NULL WHERE id='finn:9'`)
	execute(t, db, `UPDATE ads SET role_type=NULL WHERE id='finn:10'`)
	execute(t, db, `UPDATE ads SET role_type='mobile' WHERE id='finn:11'`)
	execute(t, db, `UPDATE ads SET label='senior' WHERE id='finn:12'`)
	execute(t, db, `UPDATE ads SET is_programming_job=NULL WHERE id='finn:13'`)
	execute(t, db, `UPDATE ads SET is_programming_job=0 WHERE id='finn:14'`)
	return store
}

type linkCase struct {
	name    string
	limit   int
	targets config.Targets
	want    []string
}

func TestShouldLimitMissingLinksToNewestMatches(t *testing.T) {
	t.Parallel()
	levels := []string{"junior", "none"}
	for _, tc := range []linkCase{
		{"should return all matches", -1, linkTargets(true, levels), []string{"finn:3", "finn:2", "finn:1"}},
		{"should respect the limit", 2, linkTargets(true, levels), []string{"finn:3", "finn:2"}},
		{"should return nothing for zero", 0, linkTargets(true, levels), nil},
		{"should include masters", -1, linkTargets(false, levels), []string{"finn:4", "finn:3", "finn:2", "finn:1"}},
		{"should keep only unlabelled ads", -1, linkTargets(true, nil), []string{"finn:1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := missingLinks(t)

			items, err := store.PendingApplyURLs(t.Context(), "finn", tc.limit, tc.targets)
			requireReadSuccess(t, err)
			checkAds(t, store, items, tc.want...)
		})
	}
}

func dueLinks(t *testing.T) *ads.Store {
	t.Helper()
	store, db := queueStore(t, "finn:1", "finn:2", "finn:3", "finn:4", "finn:5", "finn:6", "finn:7", "finn:8", "finn:9", "finn:10", "finn:11", "finn:12", "finn:13", "finn:14", "finn:15", "finn:16", "finn:17")
	execute(t, db, linkDefaultsSQL)
	execute(t, db, `UPDATE ads SET apply_url='U'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T08:00:00+00:00', deadline='bad' WHERE id='finn:1'`)
	execute(t, db, `UPDATE ads SET deadline='2026-10-09', role_type='backend', label='junior' WHERE id='finn:2'`)
	execute(t, db, `UPDATE ads SET apply_checked_at='2026-10-09T07:00:00+00:00' WHERE id='finn:3'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T10:00:00+00:00', apply_checked_at='2026-10-09T08:00:00+00:00', apply_status='blocked' WHERE id='finn:4'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T10:00:00+00:00', requires_master=1 WHERE id='finn:5'`)
	execute(t, db, `UPDATE ads SET apply_checked_at='2026-10-09T09:00:00+00:00' WHERE id='finn:6'`)
	execute(t, db, `UPDATE ads SET apply_status='expired' WHERE id='finn:7'`)
	execute(t, db, `UPDATE ads SET apply_status='skipped' WHERE id='finn:8'`)
	execute(t, db, `UPDATE ads SET deadline='2026-10-08' WHERE id='finn:9'`)
	execute(t, db, `UPDATE ads SET active=0 WHERE id='finn:10'`)
	execute(t, db, `UPDATE ads SET role_type='mobile' WHERE id='finn:11'`)
	execute(t, db, `UPDATE ads SET label='senior' WHERE id='finn:12'`)
	execute(t, db, `UPDATE ads SET is_programming_job=0 WHERE id='finn:13'`)
	execute(t, db, `UPDATE ads SET apply_url=NULL WHERE id='finn:14'`)
	execute(t, db, `UPDATE ads SET role_type=NULL WHERE id='finn:15'`)
	execute(t, db, `UPDATE ads SET is_programming_job=NULL WHERE id='finn:16'`)
	execute(t, db, `UPDATE ads SET first_seen='2026-10-09T11:00:00+00:00', label='error' WHERE id='finn:17'`)
	return store
}

func TestShouldPreferUncheckedLinks(t *testing.T) {
	t.Parallel()
	levels := []string{"junior", "none"}
	for _, tc := range []linkCase{
		{"should return all matches", -1, linkTargets(true, levels), []string{"finn:17", "finn:2", "finn:1", "finn:4", "finn:3"}},
		{"should respect the limit", 3, linkTargets(true, levels), []string{"finn:17", "finn:2", "finn:1"}},
		{"should return nothing for zero", 0, linkTargets(true, levels), nil},
		{"should include masters", -1, linkTargets(false, levels), []string{"finn:17", "finn:5", "finn:2", "finn:1", "finn:4", "finn:3"}},
		{"should keep only unlabelled ads", -1, linkTargets(true, nil), []string{"finn:1", "finn:4", "finn:3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := dueLinks(t)

			items, err := store.PendingApplyChecks(t.Context(), readCutoff(), readCutoff(), tc.limit, tc.targets)
			requireReadSuccess(t, err)
			checkAds(t, store, items, tc.want...)
		})
	}
}

func TestShouldKeepLinkOrderWhenFirstSeenMatches(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		check bool
		want  string
	}{
		{"should fetch by source order", false, "finn:10"},
		{"should check by insertion order", true, "finn:2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, db := queueStore(t, "finn:2", "finn:10")
			execute(t, db, linkDefaultsSQL)
			targets := linkTargets(true, []string{"junior", "none"})
			var items []ads.Ad
			var err error
			if tc.check {
				execute(t, db, "UPDATE ads SET apply_url='U'")
				items, err = store.PendingApplyChecks(t.Context(), readCutoff(), readCutoff(), 1, targets)
			} else {
				items, err = store.PendingApplyURLs(t.Context(), "finn", 1, targets)
			}
			requireReadSuccess(t, err)
			checkAds(t, store, items, tc.want)
		})
	}
}

func classificationQueue(t *testing.T) *ads.Store {
	t.Helper()
	store, db := queueStore(t, "finn:1", "finn:10", "finn:2", "finn:3", "finn:4", "finn:5", "finn:6", "finn:7", "finn:8", "finn:9", "finn:11")
	execute(t, db, `UPDATE ads SET description='x', deadline='2026-10-09', requires_master=1, is_programming_job=0, role_type='backend', apply_url='U', apply_status='active', apply_checked_at='2026-10-09T08:00:00+00:00'`)
	execute(t, db, `UPDATE ads SET label_attempts=1 WHERE id='finn:1'`)
	execute(t, db, `UPDATE ads SET assessment_version='v2', label_attempts=2 WHERE id='finn:2'`)
	execute(t, db, `UPDATE ads SET label='mid', assessment_version='v1', label_attempts=3 WHERE id='finn:3'`)
	execute(t, db, `UPDATE ads SET label='mid', label_attempts=2 WHERE id='finn:4'`)
	execute(t, db, `UPDATE ads SET label='mid', assessment_version='v2', label_attempts=2 WHERE id='finn:5'`)
	execute(t, db, `UPDATE ads SET active=0, label='mid', assessment_version='v1', label_attempts=2 WHERE id='finn:6'`)
	execute(t, db, `UPDATE ads SET description=NULL, label='mid', assessment_version='v1', label_attempts=2 WHERE id='finn:7'`)
	execute(t, db, `UPDATE ads SET label='mid', assessment_version='v1' WHERE id='finn:8'`)
	execute(t, db, `UPDATE ads SET active=0 WHERE id='finn:9'`)
	execute(t, db, `UPDATE ads SET description=NULL WHERE id='finn:11'`)
	return store
}

func TestShouldListUnlabelledAdsBelowLimit(t *testing.T) {
	t.Parallel()
	store := classificationQueue(t)

	items, err := store.PendingClassifications(t.Context(), 2)
	requireReadSuccess(t, err)
	checkAds(t, store, items, "finn:1", "finn:10")
}

func TestShouldListExhaustedAdsWithStaleOrMissingClassification(t *testing.T) {
	t.Parallel()
	store := classificationQueue(t)

	items, err := store.ExhaustedClassifications(t.Context(), 2, "v2")
	requireReadSuccess(t, err)
	checkAds(t, store, items, "finn:2", "finn:3", "finn:4")
}

func TestShouldListStaleClassifiedAds(t *testing.T) {
	t.Parallel()
	store := classificationQueue(t)

	items, err := store.OutdatedClassifications(t.Context(), "v2")
	requireReadSuccess(t, err)
	checkAds(t, store, items, "finn:3", "finn:4", "finn:8")
}
