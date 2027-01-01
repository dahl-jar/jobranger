package adstests

import (
	"database/sql"
	_ "embed"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

//go:embed queries/block_ad.sql
var blockAdSQL string

const storedRowSQL = "SELECT * FROM ads WHERE id = $id"

func storedRow(t *testing.T, db *database.Database, adID string) map[string]any {
	t.Helper()
	rows, err := database.Collect(t.Context(), db, scanStoredRow, storedRowSQL, sql.Named("id", adID))
	requireReadSuccess(t, err)
	if len(rows) != 1 || len(rows[0]) != 35 {
		t.Fatalf("want one 35-column ad for %s, got %v", adID, rows)
	}
	return rows[0]
}

func scanStoredRow(rows *sql.Rows) (map[string]any, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	values := make([]any, len(columns))
	targets := make([]any, len(columns))
	for i := range columns {
		targets[i] = &values[i]
	}
	if err := rows.Scan(targets...); err != nil {
		return nil, err
	}
	row := make(map[string]any, len(columns))
	for i, name := range columns {
		row[name] = values[i]
	}
	return row, nil
}

const (
	writeID       = "finn:1"
	blockedID     = "finn:2"
	seenAt        = "2026-10-05T10:00:00.120000+00:00"
	hourLater     = "2026-10-05T11:00:00.120000+00:00"
	twoHoursLater = "2026-10-05T12:00:00.120000+00:00"
)

func writeTime(hours int) time.Time {
	return time.Date(2026, time.October, 5, 12+hours, 0, 0, 120000900, time.FixedZone("", 7200))
}

type writeFixture struct {
	*ads.Store
	db     *database.Database
	reads  int
	offset int
	want   map[string]map[string]any
}

func writeStore(t *testing.T, ids ...string) *writeFixture {
	t.Helper()
	db := openAdDatabase(t)
	fixture := &writeFixture{db: db, want: make(map[string]map[string]any)}
	fixture.Store = ads.NewStore(db, func() time.Time {
		at := writeTime(fixture.offset + fixture.reads)
		fixture.reads++
		return at
	})
	for _, id := range ids {
		putAd(t, db, id, seenAt)
		fixture.seed(t, id, `UPDATE ads SET title='Go  Developer', company='Acme ASA', published=?, deadline='2026-10-04', url='/job',
 description='old', label='mid', summary='brief', requires_master=1, is_programming_job=1, display_title='Dev', role_type='backend',
 technologies='["Go", "<&>"]', requirements='["Ø"]', assessment='{"a": 1}', apply_url='/old', apply_status='unknown',
 apply_checked_at='2026-10-04T12:00:00+02:00', republished=1, assessment_version='v1', dedup_key='acme:go developer' WHERE id=?`, seenAt)
	}
	return fixture
}

func (fixture *writeFixture) previousReport(t *testing.T, id string) map[string]any {
	t.Helper()
	fixture.seed(t, id, "UPDATE ads SET label_attempts=2, description_attempts=1, first_classified_at=?, classified_at=?, reported_at=? WHERE id=?",
		seenAt, hourLater, seenAt)
	return fixture.want[id]
}

func (fixture *writeFixture) checkRollback(t *testing.T, err error, prefix string, reads int) {
	t.Helper()
	if !errors.Is(err, sqlite3.ErrConstraintTrigger) || !strings.HasPrefix(err.Error(), prefix+": ") {
		t.Errorf("got %v, want trigger failure for %s", err, prefix)
	}
	fixture.check(t, reads, nil)
}

func (fixture *writeFixture) check(t *testing.T, reads int, err error) {
	t.Helper()
	if fixture.reads != reads {
		t.Errorf("clock reads = %d, want %d", fixture.reads, reads)
	}
	db, want := fixture.db, fixture.want
	requireReadSuccess(t, err)
	var count int
	requireReadSuccess(t, db.QueryRow(t.Context(), "SELECT COUNT(*) FROM ads").Scan(&count))
	if count != len(want) {
		t.Errorf("stored ads = %d, want %d", count, len(want))
	}
	for id, row := range want {
		got := storedRow(t, db, id)
		if !maps.Equal(got, row) {
			t.Errorf("%s = %#v, want %#v", id, got, row)
		}
	}
}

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
