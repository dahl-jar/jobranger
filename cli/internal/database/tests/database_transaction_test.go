package databasetests

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattn/go-sqlite3"
)

func TestShouldReturnDeferredConstraintFailure(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))
	executeSQL(t, db, "CREATE TABLE sample(id INTEGER PRIMARY KEY, parent INTEGER REFERENCES sample(id) DEFERRABLE INITIALLY DEFERRED)")
	var inserted bool

	err := db.InTransaction(t.Context(), func(ctx context.Context, transaction *sql.Tx) error {
		_, err := transaction.ExecContext(ctx, "INSERT INTO sample VALUES (1,2)")
		inserted = err == nil
		return err
	})

	if !inserted {
		t.Fatalf("expected successful insert before commit, got %v", err)
	}
	wantCode(t, err, sqlite3.ErrConstraintForeignKey)
	wantRow(t, db.QueryRow(t.Context(), countSample), 0)
}

func TestShouldUndoWritesWhenWorkFails(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))
	executeSQL(t, db, createSample)

	err := db.InTransaction(t.Context(), func(ctx context.Context, transaction *sql.Tx) error {
		_, err := transaction.ExecContext(ctx, insertSample)
		checkDatabaseError(t, err)
		return fs.ErrInvalid
	})

	if !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("work error = %v, want invalid", err)
	}
	wantRow(t, db.QueryRow(t.Context(), countSample), 0)
}

func TestShouldUndoWritesWhenWorkPanics(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))
	executeSQL(t, db, createSample)

	func() {
		defer func() {
			caught := recover()
			failure, ok := caught.(error)
			if !ok || !errors.Is(failure, fs.ErrInvalid) {
				t.Fatalf("panic = %v, want invalid", caught)
			}
		}()

		err := db.InTransaction(t.Context(), func(ctx context.Context, transaction *sql.Tx) error {
			_, err := transaction.ExecContext(ctx, insertSample)
			checkDatabaseError(t, err)
			panic(fs.ErrInvalid)
		})
		checkDatabaseError(t, err)
	}()

	wantRow(t, db.QueryRow(t.Context(), countSample), 0)

	commitSQL(t, db, "INSERT INTO sample VALUES (2)")

	wantRow(t, db.QueryRow(t.Context(), countSample), 1)
	wantRow(t, db.QueryRow(t.Context(), "SELECT id FROM sample"), 2)
}

func TestShouldAllowAnotherWriteAfterDiskFills(t *testing.T) {
	t.Parallel()
	db := openDatabase(t, filepath.Join(t.TempDir(), "x.db"))
	executeSQL(t, db, "CREATE TABLE sample(value BLOB)")
	executeSQL(t, db, "PRAGMA max_page_count=1")
	const insertNull = "INSERT INTO sample VALUES (NULL)"

	err := db.InTransaction(t.Context(), func(ctx context.Context, transaction *sql.Tx) error {
		if _, err := transaction.ExecContext(ctx, insertNull); err != nil {
			return err
		}
		_, err := transaction.ExecContext(ctx, "INSERT INTO sample VALUES (zeroblob(1048576))")
		return err
	})

	wantCode(t, err, sqlite3.ErrNoExtended(sqlite3.ErrFull))
	if !strings.HasSuffix(err.Error(), "\ncannot rollback - no transaction is active") {
		t.Errorf("want rollback error after disk full, got %v", err)
	}
	wantRow(t, db.QueryRow(t.Context(), countSample), 0)

	commitSQL(t, db, insertNull)

	wantRow(t, db.QueryRow(t.Context(), countSample), 1)
}
