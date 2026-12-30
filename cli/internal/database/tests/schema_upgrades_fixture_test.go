package databasetests

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

const backupSuffix = ".before-upgrade"

func versionConnection(t *testing.T, path, mode string) *sql.DB {
	t.Helper()
	address := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode}
	connection, err := sql.Open("sqlite3", address.String())
	checkDatabaseError(t, err)
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { checkDatabaseError(t, connection.Close()) })
	return connection
}

func seedVersion(t *testing.T, path string, number int) *sql.DB {
	t.Helper()
	connection := versionConnection(t, path, "rwc")
	for step := 1; step <= number; step++ {
		files, err := filepath.Glob(fmt.Sprintf("../upgrades/%04d_*.sql", step))
		if err != nil || len(files) != 1 {
			t.Fatalf("upgrade %d: files %v, error %v", step, files, err)
		}
		seedSQL(t, connection, string(fileBytes(t, files[0])))
	}
	if number > 0 {
		seedSQL(t, connection, "INSERT INTO state (key, value) VALUES ('schema_version', ?)", strconv.Itoa(number))
	}
	return connection
}

func seedSQL(t *testing.T, connection *sql.DB, query string, arguments ...any) {
	t.Helper()
	_, err := connection.ExecContext(t.Context(), query, arguments...)
	checkDatabaseError(t, err)
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	checkDatabaseError(t, err)
	return content
}

func storedText(t *testing.T, path, query string, arguments ...any) string {
	t.Helper()
	connection := versionConnection(t, path, "ro")
	defer func() { checkDatabaseError(t, connection.Close()) }()
	var value string
	checkDatabaseError(t, connection.QueryRowContext(t.Context(), query, arguments...).Scan(&value))
	return value
}

func wantVersion(t *testing.T, path, want string) {
	t.Helper()
	wantValue(t, storedText(t, path, "SELECT value FROM state WHERE key = 'schema_version'"), want)
}

func schemaNames(t *testing.T, path, kind string) string {
	t.Helper()
	return storedText(t, path, "SELECT group_concat(name, ',' ORDER BY name) FROM sqlite_master WHERE type = ? AND name NOT GLOB 'sqlite_*' AND sql IS NOT NULL", kind)
}

func wantNoCopy(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path + backupSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected no safety copy, lstat: %v", err)
	}
}

func wantSuccessfulUpgrade(t *testing.T, opened *database.Database, err error) {
	t.Helper()
	checkDatabaseError(t, err)
	t.Cleanup(func() { checkDatabaseError(t, opened.Close()) })
}

func wantRejectedUpgrade(t *testing.T, opened *database.Database, err error) {
	t.Helper()
	if err == nil {
		checkDatabaseError(t, opened.Close())
		t.Fatal("expected open to fail")
	}
}

func seedAd(t *testing.T, connection *sql.DB, id string, label, classified any) {
	t.Helper()
	seedSQL(t, connection, `INSERT INTO ads (id, source_id, source, title, company, url, dedup_key, first_seen, label_attempts, label, classified_at)
 VALUES (?, ?, 's', 't', 'c', 'u', 'k', 'F', 2, ?, ?)`, id, id, label, classified)
}

func inspectCopy(t *testing.T, target string) {
	t.Helper()
	saved := versionConnection(t, target, "ro")
	defer func() { checkDatabaseError(t, saved.Close()) }()
	wantRow(t, saved.QueryRowContext(t.Context(), "PRAGMA integrity_check"), "ok")
	wantRow(t, saved.QueryRowContext(t.Context(), "PRAGMA journal_mode"), "delete")
	wantRow(t, saved.QueryRowContext(t.Context(), "SELECT value FROM state WHERE key='schema_version'"), "2")
	wantRow(t, saved.QueryRowContext(t.Context(), "SELECT value FROM state WHERE key='nav_position'"), "last")
	wantRow(t, saved.QueryRowContext(t.Context(), "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='decisions'"), "0")
}

func wantNoLeftovers(t *testing.T, target string) {
	t.Helper()
	for _, suffix := range []string{"-journal", "-wal", "-shm", ".tmp", ".tmp-journal", ".tmp-wal", ".tmp-shm"} {
		if _, err := os.Lstat(target + suffix); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected no %s: %v", target+suffix, err)
		}
	}
}

func placeBlocker(t *testing.T, path, old string, kind fs.FileMode) {
	t.Helper()
	checkDatabaseError(t, os.WriteFile(old, []byte("old"), 0o600))
	switch {
	case kind == fs.ModeSymlink:
		checkDatabaseError(t, os.Symlink(old, path))
	case kind.IsDir():
		checkDatabaseError(t, os.Mkdir(path, 0o700))
	default:
		writePartial(t, path)
	}
}

func wantBlocker(t *testing.T, path, old string, kind fs.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Type() != kind {
		t.Fatalf("blocker changed at %s: %v, %v", path, info, err)
	}
	if kind == fs.ModeSymlink {
		if got, err := os.Readlink(path); err != nil || got != old {
			t.Errorf("link destination = %q, %v; want %q", got, err, old)
		}
	}
	if kind.IsRegular() && string(fileBytes(t, path)) != "partial" {
		t.Error("blocking file changed")
	}
}

func wantCopyFailure(t *testing.T, err error, target string) *database.CopyError {
	t.Helper()
	failure, ok := errors.AsType[*database.CopyError](err)
	if !ok || failure.Path != target || failure.Err == nil {
		t.Fatalf("open = %v, want copy error for %s", err, target)
	}
	if _, ok := errors.AsType[*database.UpgradeError](err); ok {
		t.Errorf("copy failure reported as upgrade: %v", err)
	}
	want := "safety copy failed path=" + target + ": " + failure.Err.Error()
	if failure.Error() != want || !errors.Is(err, failure.Err) {
		t.Errorf("copy error = %v, want %s wrapping cause", failure, want)
	}
	return failure
}

func closeSeed(t *testing.T, path string, version int, queries ...string) {
	t.Helper()
	connection := seedVersion(t, path, version)
	for _, query := range queries {
		seedSQL(t, connection, query)
	}
	checkDatabaseError(t, connection.Close())
}

func writePartial(t *testing.T, path string) {
	t.Helper()
	checkDatabaseError(t, os.WriteFile(path, []byte("partial"), 0o600))
}
