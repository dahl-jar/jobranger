package databasetests

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/database"
	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func TestShouldKeepDatabasePrivate(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "a?b#c%d e")
	path := filepath.Join(folder, "x.db")

	db := openDatabase(t, path)

	wantMode(t, folder, 0o700)
	wantMode(t, path, 0o600)
	const stateTable = "SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='state'"
	wantRow(t, db.QueryRow(t.Context(), stateTable), 1)
	checkDatabaseError(t, db.Close())

	checkDatabaseError(t, os.Chmod(folder, 0o755))
	checkDatabaseError(t, os.Chmod(path, 0o644))
	var reports []privatefiles.Tightened

	reopened, err := database.Open(t.Context(), path, func(change privatefiles.Tightened) { reports = append(reports, change) })

	checkDatabaseError(t, err)
	checkDatabaseError(t, reopened.Close())
	wantMode(t, folder, 0o700)
	wantMode(t, path, 0o600)
	want := []privatefiles.Tightened{{Name: "a?b#c%d e", Folder: true}, {Name: "x.db"}}
	if !slices.Equal(reports, want) {
		t.Errorf("reports = %v, want %v", reports, want)
	}
}

func TestShouldRefuseUnsafeDatabasePaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, reason string
		create       func(string) error
	}{
		{"should refuse a symbolic link", "symbolic link", func(path string) error {
			target := path + ".target"
			if err := os.WriteFile(target, nil, 0o644); err != nil {
				return err
			}
			if err := os.Chmod(target, 0o644); err != nil {
				return err
			}
			return os.Symlink(target, path)
		}},
		{"should refuse a named pipe", "not a regular file", func(path string) error { return syscall.Mkfifo(path, 0o600) }},
		{"should refuse a folder", "not a regular file", func(path string) error { return os.Mkdir(path, 0o700) }},
	} {
		for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
			t.Run(tc.name+suffix, func(t *testing.T) {
				t.Parallel()
				refuse := func(path string) {
					blocker := path + suffix
					checkDatabaseError(t, tc.create(blocker))
					db, err := database.Open(t.Context(), path, nil)
					failure, ok := errors.AsType[*privatefiles.FileError](err)
					if db != nil || !ok || failure.Path != blocker || failure.Reason != tc.reason {
						t.Errorf("Open = %v, %v; want nil, %s at %s", db, err, tc.reason, blocker)
					}
				}
				path := filepath.Join(t.TempDir(), "data.db")
				refuse(path)
				if suffix == "" {
					return
				}
				if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("data.db after refusal: %v, want not found", err)
				}
				existing := filepath.Join(t.TempDir(), "x.db")
				closeSeed(t, existing, 5)
				before := fileBytes(t, existing)
				refuse(existing)
				if !slices.Equal(before, fileBytes(t, existing)) {
					t.Error("refusal changed the database")
				}
			})
		}
	}
}

func TestShouldRejectUnreadableDatabaseContents(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "x.db")
	checkDatabaseError(t, os.WriteFile(path, []byte("this is no database"), 0o600))

	db, err := database.Open(t.Context(), path, nil)

	wantCode(t, err, sqlite3.ErrNoExtended(sqlite3.ErrNotADB))
	if db != nil || !strings.HasPrefix(err.Error(), "open database "+path+": ") {
		t.Errorf("Open = %v, %v; want nil and open error for %s", db, err, path)
	}
}

func TestShouldKeepJournalMode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		mode     string
		suffixes []string
	}{
		{"delete", []string{"-journal"}}, {"wal", []string{"-wal", "-shm"}},
	} {
		t.Run("should preserve "+tc.mode, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "x.db")
			first := openDatabase(t, path)
			if tc.mode == "wal" {
				executeSQL(t, first, "PRAGMA journal_mode=WAL")
			}
			checkDatabaseError(t, first.Close())

			db := openDatabase(t, path)

			wantRow(t, db.QueryRow(t.Context(), "PRAGMA journal_mode"), tc.mode)
			wantRow(t, db.QueryRow(t.Context(), "PRAGMA foreign_keys"), 1)
			wantRow(t, db.QueryRow(t.Context(), "PRAGMA synchronous"), 2)
			wantRow(t, db.QueryRow(t.Context(), "PRAGMA busy_timeout"), 5000)

			err := db.InTransaction(t.Context(), func(ctx context.Context, transaction *sql.Tx) error {
				if _, err := transaction.ExecContext(ctx, createSample); err != nil {
					return err
				}
				for _, suffix := range tc.suffixes {
					wantMode(t, path+suffix, 0o600)
				}
				return nil
			})

			checkDatabaseError(t, err)
		})
	}
}

func TestShouldKeepWriteLockOnSecondOpen(t *testing.T) {
	t.Parallel()
	if path := os.Getenv("JOBRANGER_LOCK_PATH"); path != "" {
		connection, err := sql.Open("sqlite3", path+"?_busy_timeout=0&_txlock=immediate")
		checkDatabaseError(t, err)
		defer connection.Close()

		transaction, err := connection.BeginTx(t.Context(), nil)

		if err == nil {
			checkDatabaseError(t, transaction.Rollback())
		}
		wantCode(t, err, sqlite3.ErrNoExtended(sqlite3.ErrBusy))
		return
	}

	path := filepath.Join(t.TempDir(), "x.db")
	db := openDatabase(t, path)
	executeSQL(t, db, createSample)
	executable, err := os.Executable()
	checkDatabaseError(t, err)

	err = db.InTransaction(t.Context(), func(ctx context.Context, _ *sql.Tx) error {
		second, err := database.Open(ctx, path, nil)
		if err != nil {
			return err
		}
		checkDatabaseError(t, second.Close())

		child := exec.CommandContext(ctx, executable, "-test.run=^TestShouldKeepWriteLockOnSecondOpen$")
		child.Env = []string{"HOME=" + os.Getenv("HOME"), "GOCOVERDIR=" + os.Getenv("GOCOVERDIR"), "JOBRANGER_LOCK_PATH=" + path}
		output, err := child.CombinedOutput()
		if err != nil {
			t.Errorf("lock probe: %s", output)
		}
		return err
	})

	checkDatabaseError(t, err)

	commitSQL(t, db, insertSample)
	wantRow(t, db.QueryRow(t.Context(), countSample), 1)
}

func TestShouldWaitForWriterAfterCancellation(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "x.db")
	writer := openDatabase(t, path)
	executeSQL(t, writer, createSample)
	waiting := openDatabase(t, path)

	err := writer.InTransaction(t.Context(), func(ctx context.Context, _ *sql.Tx) error {
		deadline, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		start := time.Now()
		changed, err := waiting.Exec(deadline, insertSample)
		elapsed := time.Since(start)

		wantCode(t, err, sqlite3.ErrNoExtended(sqlite3.ErrBusy))
		if changed != 0 || !errors.Is(deadline.Err(), context.DeadlineExceeded) || elapsed < 4900*time.Millisecond {
			t.Errorf("changed %d, deadline %v, waited %v; want 0, expired, at least 4.9s", changed, deadline.Err(), elapsed)
		}
		return nil
	})

	checkDatabaseError(t, err)
}

func TestShouldFinishStartedCalls(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "x.db"), nil)
	checkDatabaseError(t, err)
	t.Cleanup(func() { checkDatabaseError(t, db.Close()) })

	_, err = db.Exec(ctx, createSample)
	checkDatabaseError(t, err)

	err = db.InTransaction(ctx, func(ctx context.Context, transaction *sql.Tx) error {
		_, err := transaction.ExecContext(ctx, "INSERT INTO sample VALUES (?)", 7)
		return err
	})
	checkDatabaseError(t, err)

	changed, err := db.Exec(ctx, "UPDATE sample SET id=? WHERE id=?", 8, 7)
	checkDatabaseError(t, err)
	wantValue(t, changed, int64(1))

	values, err := database.Collect(ctx, db, scanInteger, "SELECT id FROM sample")
	checkDatabaseError(t, err)
	if !slices.Equal(values, []int{8}) {
		t.Errorf("ids = %v, want [8]", values)
	}

	row := db.QueryRow(ctx, countSample)
	wantRow(t, row, 1)
}

const twoRows = "SELECT 7 UNION ALL SELECT 3"

func TestShouldCollectRowsInOrder(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))

	values, err := database.Collect(t.Context(), db, scanInteger, twoRows)

	checkDatabaseError(t, err)
	if !slices.Equal(values, []int{7, 3}) {
		t.Errorf("values = %v, want [7 3]", values)
	}

	empty, err := database.Collect(t.Context(), db, scanInteger, "SELECT 7 WHERE 0")

	checkDatabaseError(t, err)
	if empty != nil {
		t.Errorf("empty result = %#v, want nil", empty)
	}
}

func TestShouldDiscardRowsOnScanFailure(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))

	values, err := database.Collect(t.Context(), db, func(rows *sql.Rows) (int, error) {
		value, err := scanInteger(rows)
		if value == 3 {
			return 0, fs.ErrInvalid
		}
		return value, err
	}, twoRows)

	if values != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("Collect = %#v, %v; want nil, invalid", values, err)
	}
	wantRow(t, db.QueryRow(t.Context(), "SELECT 9"), 9)
}

func TestShouldDiscardRowsOnIterationFailure(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))
	var scanned []int

	values, err := database.Collect(t.Context(), db, func(rows *sql.Rows) (int, error) {
		value, err := scanInteger(rows)
		scanned = append(scanned, value)
		return value, err
	}, "SELECT 7 UNION ALL SELECT json_extract('bad','$')")

	if values != nil || err == nil || err.Error() != "malformed JSON" || !slices.Equal(scanned, []int{7}) {
		t.Errorf("Collect = %#v, %v after %v; want nil, malformed JSON after [7]", values, err, scanned)
	}
	wantRow(t, db.QueryRow(t.Context(), "SELECT 9"), 9)
}

func copyCrashFiles(t *testing.T, source, suffix string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crashed.db")
	for _, ending := range []string{"", suffix} {
		checkDatabaseError(t, os.WriteFile(path+ending, fileBytes(t, source+ending), 0o600))
	}
	return path
}

func TestShouldPreserveRefusedWAL(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"6", "abc", "5"} {
		t.Run("version "+version, func(t *testing.T) {
			t.Parallel()
			source := filepath.Join(t.TempDir(), "live.db")
			writer := seedVersion(t, source, 5)
			seedSQL(t, writer, "PRAGMA journal_mode=WAL")
			seedSQL(t, writer, "UPDATE state SET value=?", version)
			seedSQL(t, writer, createSample)
			seedSQL(t, writer, insertSample)
			path := copyCrashFiles(t, source, "-wal")

			opened, err := database.Open(t.Context(), path, nil)

			if version == "5" {
				wantSuccessfulUpgrade(t, opened, err)
				wantRow(t, opened.QueryRow(t.Context(), countSample), 1)
				return
			}
			wantRejectedUpgrade(t, opened, err)
			if version == "6" {
				newer, ok := errors.AsType[*database.TooNewError](err)
				if !ok || newer.Found != 6 || newer.Supported != 5 {
					t.Errorf("expected version 6 refusal, got %v", err)
				}
			} else if !errors.Is(err, database.ErrVersionNotNumber) {
				t.Errorf("expected nonnumeric version, got %v", err)
			}
			for _, suffix := range []string{"", "-wal"} {
				if !slices.Equal(fileBytes(t, source+suffix), fileBytes(t, path+suffix)) {
					t.Errorf("refusal changed %s", path+suffix)
				}
			}
		})
	}
}

func TestShouldRecoverInterruptedUpgradeSource(t *testing.T) {
	t.Parallel()
	source := filepath.Join(t.TempDir(), "live.db")
	writer := seedVersion(t, source, 2)
	seedSQL(t, writer, "PRAGMA cache_size=2")
	seedSQL(t, writer, "BEGIN IMMEDIATE")
	seedSQL(t, writer, "UPDATE state SET value=zeroblob(100000)")
	path := copyCrashFiles(t, source, "-journal")

	checkDatabaseError(t, openDatabase(t, path).Close())

	wantVersion(t, path+backupSuffix, "2")
	wantVersion(t, path, "5")
}

func TestShouldOpenThroughLinkedParent(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	other := filepath.Join(top, "other")
	empty := filepath.Join(top, "data.db")
	checkDatabaseError(t, os.MkdirAll(filepath.Join(other, "sub"), 0o700))
	checkDatabaseError(t, os.Chmod(other, 0o755))
	checkDatabaseError(t, os.Symlink("other/sub", filepath.Join(top, "link")))
	checkDatabaseError(t, os.WriteFile(empty, nil, 0o600))
	checkDatabaseError(t, os.Chmod(empty, 0o644))

	checkDatabaseError(t, openDatabase(t, top+"/link/../data.db").Close())

	wantMode(t, other, 0o700)
	wantMode(t, empty, 0o644)
	wantValue(t, len(fileBytes(t, empty)), 0)
	wantVersion(t, filepath.Join(other, "data.db"), "5")
}
