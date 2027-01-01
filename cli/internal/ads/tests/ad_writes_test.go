package adstests

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
)

func suppliedAd(id string) ads.Ad {
	ad := sampleAd(id)
	ad.Title, ad.Company, ad.URL = "Go  Developer", "Acme ASA", "/job"
	ad.Published, ad.Deadline, ad.Description = new(seenAt), new("2026-10-04"), new("old")
	ad.Label, ad.Summary, ad.DisplayTitle, ad.RoleType = new("mid"), new("brief"), new("Dev"), new("backend")
	ad.RequiresMaster, ad.IsProgrammingJob, ad.Republished = true, new(true), true
	ad.Technologies, ad.Requirements = []string{"Go", "<&>"}, []string{"Ø"}
	ad.Assessment, ad.AssessmentVersion = new(`{"a": 1}`), new("v1")
	ad.ApplyURL, ad.ApplyStatus, ad.ApplyCheckedAt = new("/old"), new("unknown"), new("2026-10-04T12:00:00+02:00")
	return ad
}

func TestShouldSaveSuppliedAdFields(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		absent bool
	}{
		{"should save all fields", false},
		{"should save absent fields", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := writeStore(t)
			fixture.want = writeStore(t, writeID).want
			ad := suppliedAd(writeID)
			if tc.absent {
				ad = sampleAd(writeID)
				ad.Title, ad.Company, ad.URL = "Go  Developer", "Acme ASA", "/job"
				ad.Technologies = nil
				want := fixture.want[writeID]
				for _, key := range []string{"published", "deadline", "description", "label", "summary", "is_programming_job", "display_title", "role_type", "assessment", "apply_url", "apply_status", "apply_checked_at", "assessment_version"} {
					want[key] = nil
				}
				want["republished"], want["requires_master"], want["technologies"], want["requirements"] = int64(0), int64(0), "[]", "[]"
			}
			ad.FirstSeen, ad.ClosedAt, ad.FirstClassifiedAt = new(twoHoursLater), new(twoHoursLater), new(twoHoursLater)

			inserted, err := fixture.Upsert(t.Context(), ad)

			if !inserted {
				t.Errorf("insert failed: %v", err)
			}
			fixture.check(t, 1, err)

			ad.FirstSeen, ad.ClosedAt, ad.FirstClassifiedAt = new(seenAt), nil, nil
			if ad.Technologies == nil {
				ad.Technologies = []string{}
			}

			got, err := fixture.ByID(t.Context(), []string{writeID})

			requireReadSuccess(t, err)
			checkAds(t, fixture.Store, got, writeID)
			if !reflect.DeepEqual(got[0], ad) {
				t.Errorf("read %+v, want %+v", got[0], ad)
			}
		})
	}
}

func TestShouldKeepOriginalAdOnRepeat(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	fixture.previousReport(t, writeID)
	ad := suppliedAd(writeID)
	ad.ID, ad.Title = "x", "Other"
	fixture.offset = 1

	inserted, err := fixture.Upsert(t.Context(), ad)

	if inserted {
		t.Error("repeat import inserted a row")
	}
	fixture.check(t, 1, err)
}

func TestShouldRejectReusedAdID(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	ad := suppliedAd("nav:4")
	ad.ID = writeID

	inserted, err := fixture.Upsert(t.Context(), ad)

	if inserted || !errors.Is(err, sqlite3.ErrConstraintPrimaryKey) || !strings.HasPrefix(err.Error(), "save ad finn:1: ") {
		t.Errorf("reused ID: inserted=%v, error=%v", inserted, err)
	}
	fixture.check(t, 1, nil)
}

func TestShouldCountFailedDescriptions(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	want := fixture.previousReport(t, writeID)
	for _, count := range []int64{2, 3} {
		want["description_attempts"] = count

		err := fixture.BumpDescriptionAttempts(t.Context(), writeID)

		fixture.check(t, 0, err)
	}
}

func TestShouldKeepLinkWhenDescriptionHasNone(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	want := fixture.previousReport(t, writeID)
	for _, tc := range []struct {
		text  string
		link  *string
		saved string
	}{{"new", nil, "/old"}, {"next", new("/new"), "/new"}, {"", new(""), ""}} {
		want["description"], want["apply_url"] = tc.text, tc.saved

		err := fixture.SetDescription(t.Context(), writeID, tc.text, tc.link)

		fixture.check(t, 0, err)
	}
}

func TestShouldRecordApplicationStatus(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	want := fixture.want[writeID]
	want["apply_status"], want["apply_checked_at"] = "Expired", hourLater

	err := fixture.SetApplyStatus(t.Context(), writeID, "Expired", writeTime(1))
	fixture.check(t, 0, err)

	want["apply_status"], want["apply_checked_at"] = "blocked", twoHoursLater

	err = fixture.SetApplyStatus(t.Context(), writeID, "blocked", writeTime(2))
	fixture.check(t, 0, err)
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

func TestShouldKeepFirstClassificationTime(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	restored := fixture.previousReport(t, writeID)
	fixture.seed(t, writeID, "UPDATE ads SET first_classified_at=NULL WHERE id=?")
	want := fixture.want[writeID]
	want["label"], want["summary"], want["requires_master"], want["is_programming_job"] = "junior", nil, int64(0), int64(0)
	want["display_title"], want["role_type"], want["technologies"], want["requirements"], want["assessment"] = nil, nil, "[]", `["SQL", "C"]`, nil
	want["assessment_version"], want["label_attempts"], want["classified_at"], want["first_classified_at"] = "v2", int64(0), seenAt, seenAt
	junior := ads.Classification{Label: "junior", Requirements: []string{"SQL", "C"}}

	err := fixture.SetClassification(t.Context(), writeID, junior, "v2")
	fixture.check(t, 1, err)

	ad := suppliedAd(writeID)
	original := ads.Classification{Label: *ad.Label, Summary: ad.Summary, RequiresMaster: true, IsProgrammingJob: true, DisplayTitle: ad.DisplayTitle, RoleType: ad.RoleType, Technologies: ad.Technologies, Requirements: ad.Requirements, Assessment: ad.Assessment}
	fixture.want[writeID] = restored
	restored["label_attempts"], restored["assessment_version"] = int64(0), "v3"

	err = fixture.SetClassification(t.Context(), writeID, original, "v3")
	fixture.check(t, 2, err)
}

func TestShouldKeepDetailsWhenLabelChanges(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	want := fixture.previousReport(t, writeID)
	want["label"], want["is_programming_job"], want["assessment"], want["classified_at"], want["assessment_version"] = "error", int64(0), nil, nil, "v2"

	err := fixture.SetLabel(t.Context(), writeID, "error", "v2")

	fixture.check(t, 0, err)
}

func TestShouldResetOutdatedUnassessedAds(t *testing.T) {
	t.Parallel()
	ids := []string{writeID, blockedID, "finn:3", "finn:4", "finn:5"}
	fixture := writeStore(t, ids...)

	for i, tc := range []struct {
		label, version *string
		active         int
		reset          bool
	}{
		{nil, nil, 1, true}, {new("error"), new("v1"), 1, true}, {new("mid"), new("v1"), 1, false}, {new("error"), new("v2"), 1, false}, {nil, new("v1"), 0, false},
	} {
		fixture.previousReport(t, ids[i])
		setColumns(t, fixture.db, "UPDATE ads SET label=?,assessment_version=?,active=? WHERE id=?", tc.label, tc.version, tc.active, ids[i])
		row := storedRow(t, fixture.db, ids[i])
		if tc.reset {
			for _, name := range []string{"label", "summary", "is_programming_job", "display_title", "role_type", "technologies", "requirements", "assessment", "classified_at"} {
				row[name] = nil
			}
			row["requires_master"], row["label_attempts"], row["assessment_version"] = int64(0), int64(0), "v2"
		}
		fixture.want[ids[i]] = row
	}

	err := fixture.ResetUnassessed(t.Context(), "v2")

	fixture.check(t, 0, err)
}

func TestShouldCountRepeatedAttempts(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID)
	first, second := fixture.want[writeID], fixture.want[blockedID]
	first["label_attempts"], second["label_attempts"] = int64(2), int64(1)

	err := fixture.BumpLabelAttempts(t.Context(), []string{writeID, "x", writeID, blockedID})

	fixture.check(t, 0, err)
}

func TestShouldReplaceReportTime(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID, blockedID)
	first := fixture.previousReport(t, writeID)
	fixture.previousReport(t, blockedID)
	first["reported_at"] = hourLater

	err := fixture.MarkReported(t.Context(), []string{writeID, "x"}, writeTime(1))

	fixture.check(t, 0, err)
}

func TestShouldLeaveOtherAdsAloneWhenIDIsMissing(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	ctx := t.Context()
	junior := ads.Classification{Label: "junior", Requirements: []string{"SQL", "C"}}
	for _, step := range []struct {
		reads int
		write func() error
	}{
		{0, func() error { return fixture.Update(ctx, ads.Ad{ID: "x"}) }},
		{0, func() error { return fixture.BumpDescriptionAttempts(ctx, "x") }},
		{0, func() error { return fixture.SetDescription(ctx, "x", "new", nil) }},
		{0, func() error { return fixture.SetApplyStatus(ctx, "x", "Expired", writeTime(1)) }},
		{0, func() error { return fixture.SetApplyStatus(ctx, "x", "expired", writeTime(1)) }},
		{1, func() error { return fixture.SetClassification(ctx, "x", junior, "v2") }},
		{1, func() error { return fixture.SetLabel(ctx, "x", "error", "v2") }},
		{2, func() error { return fixture.MarkRemoved(ctx, "x") }},
		{2, func() error { return fixture.Reopen(ctx, "x") }},
	} {
		err := step.write()

		fixture.check(t, step.reads, err)
	}
}

func TestShouldRollBackEarlierAds(t *testing.T) {
	t.Parallel()
	ids := []string{writeID, blockedID}
	for _, tc := range []struct {
		operation string
		write     func(*writeFixture) error
	}{
		{"bump label attempts", func(store *writeFixture) error { return store.BumpLabelAttempts(t.Context(), ids) }},
		{"mark reported", func(store *writeFixture) error { return store.MarkReported(t.Context(), ids, writeTime(1)) }},
		{"mark category unlisted", func(store *writeFixture) error { return store.MarkCategoryUnlisted(t.Context(), ids) }},
	} {
		t.Run("should roll back "+tc.operation, func(t *testing.T) {
			t.Parallel()
			fixture := writeStore(t, ids...)
			execute(t, fixture.db, blockAdSQL)

			err := tc.write(fixture)

			fixture.checkRollback(t, err, tc.operation+" finn:2", 0)
		})
	}
}

func TestShouldReturnWriteErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	for _, tc := range []struct {
		operation string
		reads     int
		write     func(*ads.Store) error
	}{
		{"update ad finn:2", 0, func(store *ads.Store) error { return store.Update(ctx, ads.Ad{ID: blockedID}) }},
		{"bump description attempts finn:2", 0, func(store *ads.Store) error { return store.BumpDescriptionAttempts(ctx, blockedID) }},
		{"set description finn:2", 0, func(store *ads.Store) error { return store.SetDescription(ctx, blockedID, "new", nil) }},
		{"set apply status finn:2", 0, func(store *ads.Store) error { return store.SetApplyStatus(ctx, blockedID, "expired", writeTime(1)) }},
		{"set classification finn:2", 1, func(store *ads.Store) error {
			return store.SetClassification(ctx, blockedID, ads.Classification{Label: "junior", Requirements: []string{"SQL", "C"}}, "v2")
		}},
		{"set label finn:2", 0, func(store *ads.Store) error { return store.SetLabel(ctx, blockedID, "error", "v2") }},
		{"reset unassessed ads", 0, func(store *ads.Store) error { return store.ResetUnassessed(ctx, "v2") }},
		{"mark removed finn:2", 1, func(store *ads.Store) error { return store.MarkRemoved(ctx, blockedID) }},
		{"reopen ad finn:2", 0, func(store *ads.Store) error { return store.Reopen(ctx, blockedID) }},
		{"close past deadlines", 0, func(store *ads.Store) error { _, err := store.ClosePastDeadline(ctx, writeTime(0)); return err }},
	} {
		t.Run("should report "+tc.operation, func(t *testing.T) {
			t.Parallel()
			fixture := writeStore(t, blockedID)
			switch tc.operation {
			case "reset unassessed ads":
				fixture.seed(t, blockedID, "UPDATE ads SET label='error' WHERE id=?")
			case "reopen ad finn:2":
				fixture.seed(t, blockedID, removedRow, seenAt)
			}
			execute(t, fixture.db, blockAdSQL)

			err := tc.write(fixture.Store)

			fixture.checkRollback(t, err, tc.operation, tc.reads)
		})
	}
}

func TestShouldReplaceSavedFields(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	want := fixture.previousReport(t, writeID)
	want["title"], want["company"], want["location"], want["description"] = "T", "C", "L", "D"
	want["deadline"], want["url"], want["apply_url"], want["dedup_key"] = "2027-02-01", "U", "V", "c:t"
	want["apply_status"], want["apply_checked_at"] = nil, nil
	ad := ads.Ad{ID: writeID, Title: "T", Company: "C", Location: "L", Description: new("D"), Deadline: new("2027-02-01"), URL: "U", ApplyURL: new("V")}

	err := fixture.Update(t.Context(), ad)

	fixture.check(t, 0, err)
}

func TestShouldClearRemovedFields(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	want := fixture.previousReport(t, writeID)
	want["title"], want["company"], want["location"], want["url"], want["dedup_key"] = "", "", "", "", ":"
	want["deadline"], want["description"], want["apply_url"] = nil, nil, nil
	want["apply_status"], want["apply_checked_at"] = nil, nil

	err := fixture.Update(t.Context(), ads.Ad{ID: writeID})

	fixture.check(t, 0, err)
}

func TestShouldKeepApplyStatus(t *testing.T) {
	t.Parallel()
	fixture := writeStore(t, writeID)
	ad := suppliedAd(writeID)
	ad.Title = "Developer"
	ad.ApplyStatus, ad.ApplyCheckedAt = nil, nil
	want := fixture.want[writeID]
	want["title"], want["dedup_key"] = "Developer", "acme:developer"

	err := fixture.Update(t.Context(), ad)

	fixture.check(t, 0, err)
}
