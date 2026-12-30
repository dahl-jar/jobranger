package adstests

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

const testFiles = "../../../../dotnet/cli/tests/Jobranger.Cli.Tests"

func TestShouldKeepSavedAdsAfterUpgrade(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(testFiles + "/Golden/Store/rows.json")
	requireReadSuccess(t, err)
	var expected map[string]json.RawMessage
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}

	db, path := oldDatabase(t)
	rows := savedAds(t, db)
	wantRows(t, "ads", rows, expected["ads"])
	wantDuplicateKeys(t, db, rows)
	wantAttempts(t, db, path)
	wantRows(t, "actions", savedActions(t, db), expected["actions"])
	cursors, err := database.NewState(db).Cursors(t.Context())
	requireReadSuccess(t, err)
	wantRows(t, "cursors", cursors, expected["cursors"])
}

func oldDatabase(t *testing.T) (*database.Database, string) {
	t.Helper()
	data, err := os.ReadFile(testFiles + "/TestData/Db/python-v2.db")
	requireReadSuccess(t, err)
	path := filepath.Join(t.TempDir(), "python-v2.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), path, nil)
	requireReadSuccess(t, err)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db, path
}

func savedAds(t *testing.T, db *database.Database) []map[string]any {
	t.Helper()
	store := ads.NewStore(db, nil)
	known, err := store.KnownIDs(t.Context())
	requireReadSuccess(t, err)
	saved, err := store.ByID(t.Context(), slices.Collect(maps.Keys(known)))
	requireReadSuccess(t, err)
	rows := make([]map[string]any, 0, len(saved))
	for _, ad := range saved {
		rows = append(rows, map[string]any{
			"id": ad.ID, "source": ad.Source, "source_id": ad.SourceID,
			"title": ad.Title, "company": ad.Company, "location": ad.Location, "url": ad.URL,
			"published": ad.Published, "deadline": ad.Deadline, "description": ad.Description,
			"label": ad.Label, "summary": ad.Summary, "display_title": ad.DisplayTitle,
			"role_type": ad.RoleType, "assessment": ad.Assessment, "assessment_version": ad.AssessmentVersion,
			"apply_url": ad.ApplyURL, "apply_status": ad.ApplyStatus, "apply_checked_at": ad.ApplyCheckedAt,
			"first_seen": ad.FirstSeen, "closed_at": ad.ClosedAt, "first_classified_at": ad.FirstClassifiedAt,
			"requires_master": ad.RequiresMaster, "republished": ad.Republished,
			"is_programming_job": ad.IsProgrammingJob,
			"technologies":       ad.Technologies, "requirements": ad.Requirements,
			"dedup_key": ads.DuplicateKey(ad.Company, ad.Title),
		})
	}
	return rows
}

func wantDuplicateKeys(t *testing.T, db *database.Database, rows []map[string]any) {
	t.Helper()
	const query = "SELECT dedup_key FROM ads WHERE id = ?"
	for _, row := range rows {
		var key string
		if err := db.QueryRow(t.Context(), query, row["id"]).Scan(&key); err != nil {
			t.Fatal(err)
		}
		if key != row["dedup_key"] {
			t.Errorf("%s: stored duplicate key %q, want %q", row["id"], key, row["dedup_key"])
		}
	}
}

func wantAttempts(t *testing.T, db *database.Database, path string) {
	t.Helper()
	const query = "SELECT label_attempts FROM ads WHERE id = 'finn:6'"
	var attempts int
	if err := db.QueryRow(t.Context(), query).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 {
		t.Errorf("finn:6 after upgrade: got %d label attempts, want 0", attempts)
	}

	location := url.URL{Scheme: "file", Path: path + ".before-upgrade", RawQuery: "mode=ro"}
	backup, err := sql.Open("sqlite3", location.String())
	requireReadSuccess(t, err)
	defer func() {
		if err := backup.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := backup.QueryRowContext(t.Context(), query).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Errorf("finn:6 before upgrade: got %d label attempts, want 2", attempts)
	}
}

func savedActions(t *testing.T, db *database.Database) map[string][]string {
	t.Helper()
	const query = "SELECT ad_id, action FROM ad_actions ORDER BY ad_id, action"
	pairs, err := database.Collect(t.Context(), db, func(rows *sql.Rows) ([2]string, error) {
		var pair [2]string
		err := rows.Scan(&pair[0], &pair[1])
		return pair, err
	}, query)
	requireReadSuccess(t, err)
	actions := make(map[string][]string)
	for _, pair := range pairs {
		actions[pair[0]] = append(actions[pair[0]], pair[1])
	}
	return actions
}

func wantRows(t *testing.T, section string, got any, want json.RawMessage) {
	t.Helper()
	var expected any
	if err := json.Unmarshal(want, &expected); err != nil {
		t.Fatalf("%s: %v", section, err)
	}
	actualJSON, err := json.Marshal(got)
	requireReadSuccess(t, err)
	expectedJSON, err := json.Marshal(expected)
	requireReadSuccess(t, err)
	if !bytes.Equal(actualJSON, expectedJSON) {
		t.Errorf("%s: got %s, want %s", section, actualJSON, expectedJSON)
	}
}
