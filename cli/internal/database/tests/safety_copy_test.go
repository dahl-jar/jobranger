package databasetests

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func TestShouldSaveTheLastCommittedRows(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ mode, pragma string }{
		{"delete", "PRAGMA journal_mode=delete"},
		{"wal", "PRAGMA journal_mode=wal"},
	} {
		t.Run("should copy from "+tc.mode, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "a ?#%.db")
			live := seedVersion(t, path, 2)
			target := path + backupSuffix
			wantRow(t, live.QueryRowContext(t.Context(), tc.pragma), tc.mode)
			wantRow(t, live.QueryRowContext(t.Context(), "PRAGMA wal_autocheckpoint=0"), "0")
			seedSQL(t, live, "INSERT INTO state VALUES ('nav_position','last')")
			closeSeed(t, target, 1)
			writePartial(t, target+".tmp")
			writePartial(t, target+".tmp-journal")

			for range 2 {
				db, err := database.Open(t.Context(), path, nil)

				checkDatabaseError(t, err)
				checkDatabaseError(t, db.Close())

				wantRow(t, live.QueryRowContext(t.Context(), "PRAGMA journal_mode"), tc.mode)
				wantVersion(t, path, "5")
				wantMode(t, target, 0o600)
				wantNoLeftovers(t, target)
				inspectCopy(t, target)
				wantNoLeftovers(t, target)
			}
		})
	}
}

func TestShouldPreserveThePreviousCopy(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ads.db")
	target := path + backupSuffix
	closeSeed(t, path, 2)
	closeSeed(t, target, 1)
	live, previous := fileBytes(t, path), fileBytes(t, target)
	checkDatabaseError(t, os.Mkdir(target+".tmp", 0o700))

	_, err := database.Open(t.Context(), path, nil)

	wantCopyFailure(t, err, target)
	if !bytes.Equal(live, fileBytes(t, path)) || !bytes.Equal(previous, fileBytes(t, target)) {
		t.Error("staging failure changed database bytes")
	}
	if info, err := os.Lstat(target + ".tmp"); err != nil || !info.IsDir() {
		t.Errorf("staging directory changed: %v", err)
	}
}

func TestShouldRefuseUnsafeCopies(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, suffix string
		kind         fs.FileMode
	}{
		{"should refuse a linked copy", "", fs.ModeSymlink},
		{"should refuse a folder", "", fs.ModeDir},
		{"should refuse a copy with a WAL", "-wal", 0},
		{"should refuse a linked staging journal", ".tmp-journal", fs.ModeSymlink},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			path, old := filepath.Join(folder, "ads.db"), filepath.Join(folder, "old")
			closeSeed(t, path, 4)
			target := path + backupSuffix
			blocker := target + tc.suffix
			var previous []byte
			if tc.suffix != "" {
				closeSeed(t, target, 1)
				previous = fileBytes(t, target)
			}
			if tc.suffix == ".tmp-journal" {
				writePartial(t, target+".tmp")
			}
			placeBlocker(t, blocker, old, tc.kind)

			_, err := database.Open(t.Context(), path, nil)

			failure := wantCopyFailure(t, err, target)
			if !strings.Contains(failure.Err.Error(), blocker) {
				t.Errorf("cause %v does not name %s", failure.Err, blocker)
			}
			wantVersion(t, path, "4")
			if previous != nil && !bytes.Equal(previous, fileBytes(t, target)) {
				t.Error("previous copy changed")
			}
			wantValue(t, string(fileBytes(t, old)), "old")
			if tc.suffix == ".tmp-journal" && string(fileBytes(t, target+".tmp")) != "partial" {
				t.Error("staging changed")
			}
			wantBlocker(t, blocker, old, tc.kind)
		})
	}
}

func TestShouldKeepTheNewCopyOnFolderSyncFailure(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can read a write-only folder")
	}
	folder := t.TempDir()
	path := filepath.Join(folder, "ads.db")
	target := path + backupSuffix
	closeSeed(t, path, 2)
	closeSeed(t, target, 1)
	checkDatabaseError(t, os.Chmod(folder, 0o300))

	_, err := database.Open(t.Context(), path, nil)

	checkDatabaseError(t, os.Chmod(folder, 0o700))
	wantCopyFailure(t, err, target)
	if !errors.Is(err, syscall.EACCES) {
		t.Errorf("folder sync = %v, want permission denied", err)
	}
	for _, file := range []string{path, target} {
		wantVersion(t, file, "2")
	}
}

func TestShouldKeepTheFirstCopy(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ads.db")
	closeSeed(t, path, 2)
	start := make(chan struct{})
	const openers = 2
	results := make(chan error, openers)
	ctx := t.Context()

	for range openers {
		go func() {
			<-start
			current, err := database.Open(ctx, path, nil)
			if err == nil {
				err = current.Close()
			}
			results <- err
		}()
	}
	close(start)

	for range openers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	wantVersion(t, path, "5")
	wantVersion(t, path+backupSuffix, "2")
}
