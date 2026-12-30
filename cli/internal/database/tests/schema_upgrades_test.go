package databasetests

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func TestShouldCreateTheSharedSchema(t *testing.T) {
	t.Parallel()
	const tables = "ad_actions,ads,application_events,applications,classification_examples,decision_vectors,decisions,devices,runs,state,usage_days"
	const indexes = "ix_ads_closed_at,ix_ads_dedup_key,ix_application_events_application,ix_runs_started_at,uq_ads_source_source_id,uq_applications_ad_id"
	for _, kind := range []string{"missing", "empty"} {
		t.Run("should create tables when file is "+kind, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "ads.db")
			if kind == "empty" {
				checkDatabaseError(t, os.WriteFile(path, nil, 0o600))
			}

			opened, err := database.Open(t.Context(), path, nil)

			wantSuccessfulUpgrade(t, opened, err)
			wantVersion(t, path, "5")
			wantValue(t, schemaNames(t, path, "table"), tables)
			wantValue(t, schemaNames(t, path, "index"), indexes)
			wantNoCopy(t, path)
		})
	}
}

func TestShouldBackfillClassificationDates(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ads.db")
	connection := seedVersion(t, path, 1)
	seedAd(t, connection, "a", "ok", nil)
	seedAd(t, connection, "b", "error", "C")
	seedAd(t, connection, "c", nil, "C")
	seedAd(t, connection, "d", nil, nil)
	checkDatabaseError(t, connection.Close())

	opened, err := database.Open(t.Context(), path, nil)

	wantSuccessfulUpgrade(t, opened, err)
	const query = "SELECT group_concat(id || ':' || quote(first_classified_at) || ':' || label_attempts, ',' ORDER BY id) FROM ads"
	const want = "a:'F':0,b:'C':2,c:'C':2,d:NULL:2"
	wantValue(t, storedText(t, path, query), want)
}

func TestShouldRejectInvalidVersions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text  string
		found int
	}{
		{"", 0}, {"+2", 0}, {"-1", 0}, {" 2", 0}, {"2 ", 0}, {"٢", 0}, {"2\x00x", 0}, {"2147483648", 0}, {"0006", 6}, {"2147483647", 2147483647},
	} {
		t.Run(fmt.Sprintf("should reject version %q", tc.text), func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "ads.db")
			connection := seedVersion(t, path, 5)
			seedSQL(t, connection, "UPDATE state SET value = ?", tc.text)
			checkDatabaseError(t, connection.Close())
			before := fileBytes(t, path)

			opened, err := database.Open(t.Context(), path, nil)

			wantRejectedUpgrade(t, opened, err)
			if tc.found == 0 {
				if !errors.Is(err, database.ErrVersionNotNumber) || err.Error() != "schema version is not a number" {
					t.Errorf("invalid version: %v", err)
				}
			} else {
				newer, ok := errors.AsType[*database.TooNewError](err)
				want := fmt.Sprintf("database schema %d is newer than this version supports (5)", tc.found)
				if !ok || newer.Found != tc.found || newer.Supported != 5 || newer.Error() != want {
					t.Errorf("error = %v, want %s", err, want)
				}
			}
			if !bytes.Equal(before, fileBytes(t, path)) {
				t.Error("rejected version changed the database")
			}
			wantNoCopy(t, path)
		})
	}
}

func TestShouldAcceptPaddedVersions(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ads.db")
	connection := seedVersion(t, path, 4)
	padded := strings.Repeat("0", 26) + "4\x00\x00"
	seedSQL(t, connection, "UPDATE state SET value = ?", padded)
	checkDatabaseError(t, connection.Close())

	opened, err := database.Open(t.Context(), path, nil)

	wantSuccessfulUpgrade(t, opened, err)
	wantVersion(t, path, "5")
	wantVersion(t, path+backupSuffix, padded)
}

func TestShouldStartAtOneWithoutAVersion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		number int
		query  string
	}{
		{"should start at one without key", 1, "DELETE FROM state"},
		{"should start at one for zero", 1, "UPDATE state SET value = '0'"},
		{"should start at one without state", 0, "CREATE TABLE ads (id TEXT)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "ads.db")
			connection := seedVersion(t, path, tc.number)
			seedSQL(t, connection, tc.query)
			if tc.number == 0 {
				seedSQL(t, connection, "INSERT INTO ads VALUES ('a')")
			} else {
				seedAd(t, connection, "a", nil, nil)
			}
			checkDatabaseError(t, connection.Close())
			before := fileBytes(t, path)

			opened, err := database.Open(t.Context(), path, nil)

			wantRejectedUpgrade(t, opened, err)
			if failure, ok := errors.AsType[*database.UpgradeError](err); !ok || failure.Step != 1 {
				t.Errorf("expected failure at step 1, got %v", err)
			}
			if !bytes.Equal(before, fileBytes(t, path)) {
				t.Error("database containing original ad changed")
			}
			wantNoCopy(t, path)
		})
	}
}

func TestShouldRollBackDevices(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ads.db")
	closeSeed(t, path, 2, "CREATE INDEX devices ON state(value)")
	tables := schemaNames(t, path, "table")

	opened, err := database.Open(t.Context(), path, nil)

	wantRejectedUpgrade(t, opened, err)
	failure, ok := errors.AsType[*database.UpgradeError](err)
	if !ok || failure.Step != 4 {
		t.Fatalf("expected failure at step 4, got %v", err)
	}
	if _, ok := errors.AsType[*database.CopyError](err); ok {
		t.Errorf("unexpected copy error: %v", err)
	}
	if !errors.Is(err, failure.Err) || failure.Error() != "upgrade 4 failed and was rolled back: "+failure.Err.Error() {
		t.Errorf("upgrade error: %v", err)
	}
	for _, file := range []string{path, path + backupSuffix} {
		wantVersion(t, file, "2")
		wantValue(t, schemaNames(t, file, "table"), tables)
	}
	wantCode(t, err, sqlite3.ErrNoExtended(sqlite3.ErrError))
}

func TestShouldStopOnBrokenState(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, query string }{
		{"should stop without value column", "CREATE TABLE state (key TEXT)"},
		{"should stop on null version", "CREATE TABLE state (key TEXT, value TEXT); INSERT INTO state VALUES ('schema_version', NULL)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "ads.db")
			closeSeed(t, path, 0, tc.query)

			opened, err := database.Open(t.Context(), path, nil)

			wantRejectedUpgrade(t, opened, err)
			if _, ok := errors.AsType[*database.UpgradeError](err); ok {
				t.Errorf("unexpected upgrade: %v", err)
			}
			if strings.Contains(tc.query, "NULL") {
				if !strings.Contains(err.Error(), "converting NULL to string") {
					t.Errorf("expected NULL scan error, got %v", err)
				}
			} else {
				wantCode(t, err, sqlite3.ErrNoExtended(sqlite3.ErrError))
			}
			wantNoCopy(t, path)
		})
	}
}
