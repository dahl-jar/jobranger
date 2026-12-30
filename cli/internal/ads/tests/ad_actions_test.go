package adstests

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func actionStore(t *testing.T, extraIDs ...string) (*ads.Store, *database.Database, time.Time) {
	t.Helper()
	now := readCutoff()
	store, db := newStore(t, now)
	ids := []string{"finn:1", "finn:2", "finn:3", "finn:4", "finn:5", "finn:6"}
	for _, id := range append(ids, extraIDs...) {
		putAd(t, db, id, storedCutoff)
	}
	execute(t, db, "UPDATE ads SET published = '2026-10-01', description = 'x', label = 'mid', summary = 'S', requires_master = 1, is_programming_job = 0, display_title = 'G', role_type = 'backend'")
	execute(t, db, `UPDATE ads SET technologies = '["Go"]', requirements = '["B"]', assessment = '{}', apply_url = 'U', apply_checked_at = '2026-10-09T08:00:00+00:00', republished = 1, closed_at = '2026-10-07', first_classified_at = '2026-10-09T12:00:00+00:00', assessment_version = 'v2'`)
	execute(t, db, "INSERT INTO ad_actions (ad_id, action, at) VALUES ('finn:1','show_anyway',?1), ('finn:2','show_anyway',?1), ('finn:3','show_anyway',?1), ('finn:4','show_anyway',?1)", storedCutoff)
	execute(t, db, "INSERT INTO ad_actions (ad_id, action, at) VALUES ('finn:1','applied',?1), ('finn:2','skipped',?1), ('finn:3','not_for_me',?1)", storedCutoff)
	return store, db, now
}

func TestShouldIncludeDismissedAdsMarkedForDisplay(t *testing.T) {
	t.Parallel()
	store, _, _ := actionStore(t)

	shown, err := store.ShownAnyway(t.Context())
	requireReadSuccess(t, err)
	want := map[string]bool{"finn:1": true, "finn:2": true, "finn:3": true, "finn:4": true}
	if !maps.Equal(shown, want) {
		t.Errorf("shown IDs = %v, want %v", shown, want)
	}
}

func TestShouldSkipFiltersForExplicitActions(t *testing.T) {
	t.Parallel()
	store, _, _ := actionStore(t)
	items, err := store.ByID(t.Context(), []string{"finn:1", "finn:2", "finn:3", "finn:4", "finn:5", "finn:6"})
	requireReadSuccess(t, err)
	input := []ads.Ad{items[5], items[2], items[3], items[1], items[4], items[0], items[5]}
	var visited []string

	kept, err := store.KeepReportable(t.Context(), input, func(ad ads.Ad) bool {
		visited = append(visited, ad.ID)
		return ad.ID == "finn:6"
	})
	requireReadSuccess(t, err)
	checkAds(t, store, kept, "finn:6", "finn:4", "finn:6")
	if want := []string{"finn:6", "finn:5", "finn:6"}; !slices.Equal(visited, want) {
		t.Errorf("filtered IDs = %v, want %v", visited, want)
	}
}

func TestShouldExcludeDismissedAdsFromReports(t *testing.T) {
	t.Parallel()
	store, db, now := actionStore(t, "finn:7", "finn:8", "finn:9", "finn:10", "finn:11", "finn:12")
	execute(t, db, "UPDATE ads SET active = 0 WHERE id = 'finn:7'")
	execute(t, db, "UPDATE ads SET reported_at = ? WHERE id = 'finn:8'", storedCutoff)
	execute(t, db, "UPDATE ads SET apply_status = 'expired' WHERE id = 'finn:9'")
	execute(t, db, "UPDATE ads SET deadline = '2026-10-09', apply_status = 'skipped' WHERE id = 'finn:10'")
	execute(t, db, "UPDATE ads SET deadline = 'bad' WHERE id = 'finn:11'")
	execute(t, db, "UPDATE ads SET deadline = '2026-10-08' WHERE id = 'finn:12'")

	items, err := store.Reportable(t.Context(), now, func(ad ads.Ad) bool { return ad.ID != "finn:5" })
	requireReadSuccess(t, err)
	checkAds(t, store, items, "finn:10", "finn:11", "finn:4", "finn:6")
}

func TestShouldRejectUnknownActions(t *testing.T) {
	t.Parallel()
	store, db, now := actionStore(t)
	execute(t, db, "PRAGMA ignore_check_constraints = ON")
	execute(t, db, "INSERT INTO ad_actions (ad_id, action, at) VALUES ('finn:6', 'hide', ?)", storedCutoff)
	execute(t, db, "PRAGMA ignore_check_constraints = OFF")
	var visited []string

	shown, shownErr := store.ShownAnyway(t.Context())
	items, reportErr := store.Reportable(t.Context(), now, func(ad ads.Ad) bool {
		visited = append(visited, ad.ID)
		return true
	})

	if shown != nil || items != nil || len(visited) != 0 {
		t.Errorf("shown = %v, report = %v, visited = %v, want nil results and no visits", shown, items, visited)
	}
	for operation, err := range map[string]error{"read ads shown anyway": shownErr, "read reportable ads": reportErr} {
		var unknown *ads.UnknownActionError
		if !errors.As(err, &unknown) || unknown.AdID != "finn:6" || unknown.Action != "hide" {
			t.Errorf("%s: got %v, want UnknownActionError for hide on finn:6", operation, err)
			continue
		}
		if want := operation + `: unknown ad action "hide" for "finn:6"`; err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	}
}

func TestShouldFailWhenActionsAreMissing(t *testing.T) {
	t.Parallel()
	store, db, _ := actionStore(t)
	execute(t, db, "ALTER TABLE ad_actions RENAME TO absent")

	items, err := store.KeepReportable(t.Context(), nil, func(ads.Ad) bool { return true })

	if items != nil || err == nil || err.Error() != "keep reportable ads: no such table: ad_actions" {
		t.Fatalf("got %v, %v, want nil and missing ad_actions error", items, err)
	}
	if cause := errors.Unwrap(err); cause == nil || cause.Error() != "no such table: ad_actions" {
		t.Errorf("wrapped error = %v, want no such table: ad_actions", cause)
	}
}
