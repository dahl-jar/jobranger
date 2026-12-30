package databasetests

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func openDatabase(t *testing.T, path string) *database.Database {
	t.Helper()
	db, err := database.Open(t.Context(), path, nil)
	checkDatabaseError(t, err)
	t.Cleanup(func() { checkDatabaseError(t, db.Close()) })
	return db
}

func checkDatabaseError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	checkDatabaseError(t, err)
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}

func wantCode(t *testing.T, err error, want sqlite3.ErrNoExtended) {
	t.Helper()
	failure, ok := errors.AsType[sqlite3.Error](err)
	if !ok || failure.ExtendedCode != want {
		t.Fatalf("SQLite error = %v (code %d), want code %d", err, failure.ExtendedCode, want)
	}
}

func executeSQL(t *testing.T, db *database.Database, query string) {
	t.Helper()
	_, err := db.Exec(t.Context(), query)
	checkDatabaseError(t, err)
}

func wantRow[T comparable](t *testing.T, row *sql.Row, want T) {
	t.Helper()
	var got T
	checkDatabaseError(t, row.Scan(&got))
	wantValue(t, got, want)
}

func wantValue[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func scanInteger(rows *sql.Rows) (int, error) {
	var value int
	err := rows.Scan(&value)
	return value, err
}

const (
	createSample = "CREATE TABLE sample(id INTEGER)"
	insertSample = "INSERT INTO sample VALUES (1)"
	countSample  = "SELECT count(*) FROM sample"
)

func commitSQL(t *testing.T, db *database.Database, query string) {
	t.Helper()
	err := db.InTransaction(t.Context(), func(ctx context.Context, transaction *sql.Tx) error {
		_, err := transaction.ExecContext(ctx, query)
		return err
	})
	checkDatabaseError(t, err)
}
