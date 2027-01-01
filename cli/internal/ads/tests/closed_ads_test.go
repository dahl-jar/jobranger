package adstests

import (
	"testing"
	"time"
)

const (
	thirdFinn   = "finn:3"
	otherSource = "nav:4"
	closingDay  = "2026-10-05"
	removedRow  = "UPDATE ads SET active=0, closed_at=?, closed_reason='removed' WHERE id=?"
	unlistedRow = "UPDATE ads SET category_listed=0 WHERE id=?"
	filledRow   = "UPDATE ads SET closed_at=?, closed_reason='filled' WHERE id=?"
)

func (fixture *writeFixture) seed(t *testing.T, id, query string, values ...any) {
	t.Helper()
	execute(t, fixture.db, query, append(values, id)...)
	fixture.want[id] = storedRow(t, fixture.db, id)
}

func (fixture *writeFixture) closure(id string, active int64, at, reason any) {
	row := fixture.want[id]
	row["active"], row["closed_at"], row["closed_reason"] = active, at, reason
}

func TestShouldCountOnlyPastDeadlines(t *testing.T) {
	t.Parallel()
	ids := []string{writeID, blockedID, thirdFinn, "finn:4", "finn:5", "finn:6"}
	fixture := writeStore(t, append(ids, otherSource, "finn:7", "finn:8")...)
	for i, deadline := range []any{"2026-10-04", "2026-10-05T00:15:00+02:00", closingDay, "2026-10-06", nil, "bad"} {
		fixture.seed(t, ids[i], "UPDATE ads SET deadline=? WHERE id=?", deadline)
	}
	fixture.seed(t, otherSource, removedRow, seenAt)
	fixture.seed(t, "finn:7", filledRow, seenAt)
	fixture.seed(t, "finn:8", "UPDATE ads SET active=0 WHERE id=?")
	asOf := time.Date(2026, time.October, 5, 0, 15, 0, 0, writeTime(0).Location())
	fixture.closure(writeID, 1, closingDay, "deadline")
	fixture.closure(blockedID, 1, closingDay, "deadline")
	for _, want := range []int64{2, 0} {

		count, err := fixture.ClosePastDeadline(t.Context(), asOf)

		if err != nil || count != want {
			t.Fatalf("ClosePastDeadline = %d, %v, want %d, nil", count, err, want)
		}
		fixture.check(t, 0, err)
	}
}

func TestShouldKeepDeadlineUntilReopening(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID)
	fixture.seed(t, writeID, "UPDATE ads SET closed_at=?, closed_reason='deadline' WHERE id=?", closingDay)
	ctx := t.Context()

	err := fixture.Reopen(ctx, writeID)
	fixture.check(t, 0, err)

	fixture.closure(writeID, 0, closingDay, "deadline")
	for i := range 2 {
		err := fixture.MarkRemoved(ctx, writeID)
		fixture.check(t, i+1, err)
	}

	fixture.closure(writeID, 1, nil, nil)

	err = fixture.Reopen(ctx, writeID)
	fixture.check(t, 2, err)

	fixture.closure(blockedID, 0, twoHoursLater, "removed")

	err = fixture.MarkRemoved(ctx, blockedID)
	fixture.check(t, 3, err)
}

func TestShouldUnlistOnlySelectedAds(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID)
	fixture.want[writeID]["category_listed"] = int64(0)

	err := fixture.MarkCategoryUnlisted(t.Context(), []string{writeID})

	fixture.check(t, 0, err)
}

func TestShouldReopenListedAdsAcrossSources(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID, thirdFinn, otherSource)
	fixture.seed(t, thirdFinn, filledRow, closingDay)
	fixture.seed(t, otherSource, removedRow, seenAt)
	fixture.closure(writeID, 0, seenAt, "removed")
	fixture.closure(thirdFinn, 0, closingDay, "filled")
	fixture.closure(otherSource, 1, nil, nil)

	err := fixture.SyncSourceActive(t.Context(), "finn", []string{blockedID, blockedID, otherSource})
	fixture.check(t, 1, err)

	fixture.closure(blockedID, 0, hourLater, "removed")

	err = fixture.SyncSourceActive(t.Context(), "finn", nil)
	fixture.check(t, 2, err)
}

func TestShouldCloseMissingFinnAdsInWindow(t *testing.T) {
	t.Parallel()
	const unlistedPublished = "UPDATE ads SET category_listed=0, published=? WHERE id=?"
	fixture := writeStore(t, writeID, blockedID, thirdFinn, otherSource, "finn:5", "finn:6")
	fixture.seed(t, writeID, unlistedRow)
	fixture.seed(t, "finn:6", unlistedPublished, hourLater)
	fixture.seed(t, blockedID, unlistedPublished, "2026-10-05T11:00:00.120001+00:00")
	fixture.seed(t, "finn:5", filledRow, closingDay)
	window := writeTime(1)
	fixture.closure(blockedID, 0, seenAt, "removed")
	fixture.closure(thirdFinn, 0, seenAt, "removed")
	fixture.closure("finn:5", 0, closingDay, "filled")

	err := fixture.SyncFinnActive(t.Context(), nil, nil, &window)

	fixture.check(t, 1, err)
}

func TestShouldRestoreCategoryMembership(t *testing.T) {
	t.Parallel()
	ids := []string{writeID, blockedID, thirdFinn}
	fixture := writeStore(t, ids...)
	for _, id := range ids {
		fixture.seed(t, id, removedRow, seenAt)
		fixture.seed(t, id, unlistedRow)
	}

	fixture.closure(writeID, 1, nil, nil)
	fixture.want[writeID]["category_listed"] = int64(1)
	fixture.closure(blockedID, 1, nil, nil)

	err := fixture.SyncFinnActive(t.Context(), []string{writeID, writeID}, []string{blockedID}, nil)
	fixture.check(t, 1, err)

	fixture.closure(writeID, 0, hourLater, "removed")

	err = fixture.SyncFinnActive(t.Context(), nil, nil, nil)
	fixture.check(t, 2, err)
}

func TestShouldUndoSyncWhenReopeningFails(t *testing.T) {
	t.Parallel()
	for _, operation := range []string{"sync source ads", "sync finn ads"} {
		t.Run("should undo "+operation, func(t *testing.T) {
			t.Parallel()
			fixture := writeStore(t, writeID, blockedID, thirdFinn)
			fixture.seed(t, blockedID, removedRow, seenAt)
			fixture.seed(t, thirdFinn, unlistedRow)
			execute(t, fixture.db, blockAdSQL)

			var err error
			if operation == "sync source ads" {
				err = fixture.SyncSourceActive(t.Context(), "finn", []string{blockedID, thirdFinn})
			} else {
				err = fixture.SyncFinnActive(t.Context(), []string{thirdFinn}, []string{blockedID}, nil)
			}

			fixture.checkRollback(t, err, operation, 1)
		})
	}
}

func TestShouldStopWhenCategoryListingFails(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID)
	fixture.seed(t, writeID, unlistedRow)
	fixture.seed(t, blockedID, unlistedRow)
	execute(t, fixture.db, blockAdSQL)

	err := fixture.SyncFinnActive(t.Context(), []string{writeID, blockedID}, nil, nil)

	fixture.checkRollback(t, err, "sync finn ads finn:2", 0)
}

func TestShouldUndoListingWhenRemovalFails(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID)
	fixture.seed(t, writeID, unlistedRow)
	execute(t, fixture.db, blockAdSQL)

	err := fixture.SyncFinnActive(t.Context(), []string{writeID}, nil, nil)

	fixture.checkRollback(t, err, "sync finn ads", 1)
}

func TestShouldKeepFirstClosureWhenLinkExpires(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		removed bool
	}{
		{"should close active ad", false},
		{"should keep removal", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := writeStore(t, writeID)
			if tc.removed {
				fixture.seed(t, writeID, removedRow, seenAt)
			}
			want := fixture.want[writeID]
			if !tc.removed {
				want["closed_at"], want["closed_reason"] = hourLater, "filled"
			}
			for i, at := range []string{hourLater, twoHoursLater} {
				want["apply_status"], want["apply_checked_at"] = "expired", at

				err := fixture.SetApplyStatus(t.Context(), writeID, "expired", writeTime(i+1))

				fixture.check(t, 0, err)
			}
		})
	}
}
