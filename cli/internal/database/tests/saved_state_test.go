package databasetests

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func TestShouldReturnOnlySavedCursors(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ads.db")
	current := openDatabase(t, path)
	state := database.NewState(current)

	initial, err := state.Cursors(t.Context())

	if err != nil || initial == nil || len(initial) != 0 {
		t.Fatalf("initial cursors = %v, %v; want empty map", initial, err)
	}

	for _, entry := range [][2]string{{"nav_position", "first"}, {"nav_position", "last"}, {"X", ""}, {"Schema_version", "other"}} {
		err := state.SetCursor(t.Context(), entry[0], entry[1])
		checkDatabaseError(t, err)
	}
	checkDatabaseError(t, current.Close())
	state = database.NewState(openDatabase(t, path))

	got, err := state.Cursors(t.Context())

	want := map[string]string{"nav_position": "last", "X": "", "Schema_version": "other"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("saved cursors = %v, %v; want %v", got, err, want)
	}
}

func TestShouldReturnClosedDatabaseErrors(t *testing.T) {
	t.Parallel()
	current := openDatabase(t, filepath.Join(t.TempDir(), "ads.db"))
	state := database.NewState(current)
	checkDatabaseError(t, current.Close())

	got, err := state.Cursors(t.Context())

	if err == nil || got != nil {
		t.Errorf("closed cursors = %v, %v; want nil and error", got, err)
	}

	err = state.SetCursor(t.Context(), "x", "y")

	if err == nil {
		t.Error("write to closed database succeeded")
	}
}

func TestShouldDiscardUnreadableCursors(t *testing.T) {
	t.Parallel()
	current := openDatabase(t, filepath.Join(t.TempDir(), "ads.db"))
	for _, query := range []string{"DROP TABLE state", "CREATE TABLE state(key TEXT, value TEXT)", "INSERT INTO state VALUES ('x','ok'),('y',NULL)"} {
		executeSQL(t, current, query)
	}

	state := database.NewState(current)

	got, err := state.Cursors(t.Context())

	if err == nil || got != nil {
		t.Errorf("unreadable cursors = %v, %v; want nil and error", got, err)
	}
}
