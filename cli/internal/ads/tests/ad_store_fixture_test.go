package adstests

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func requireReadSuccess(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newStore(t *testing.T, now time.Time, ids ...string) (*ads.Store, *database.Database) {
	t.Helper()
	db := openAdDatabase(t)
	for _, id := range ids {
		putAd(t, db, id, storedCutoff)
	}
	return ads.NewStore(db, func() time.Time { return now }), db
}

func openAdDatabase(t *testing.T) *database.Database {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "ads.db"), nil)
	requireReadSuccess(t, err)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close ads.db: %v", err)
		}
	})
	return db
}

func sampleAd(id string) ads.Ad {
	source, sourceID, _ := strings.Cut(id, ":")
	return ads.Ad{
		ID:           id,
		Source:       source,
		SourceID:     sourceID,
		Title:        "Go",
		Company:      "Acme",
		Location:     "Oslo",
		URL:          "https://example.org/" + id,
		Technologies: []string{},
		Requirements: []string{},
	}
}

func putAd(t *testing.T, db *database.Database, id, firstSeen string) {
	t.Helper()
	const insert = `INSERT INTO ads (id, source, source_id, title, company, location, url, dedup_key, first_seen)
 VALUES (?, ?, ?, ?, ?, ?, ?, 'acme:go', ?)`
	ad := sampleAd(id)
	execute(t, db, insert, ad.ID, ad.Source, ad.SourceID, ad.Title, ad.Company, ad.Location, ad.URL, firstSeen)
}

func execute(t *testing.T, db *database.Database, query string, arguments ...any) {
	t.Helper()
	if _, err := db.Exec(t.Context(), query, arguments...); err != nil {
		t.Fatal(err)
	}
}

func checkAds(t *testing.T, store *ads.Store, items []ads.Ad, err error, wantIDs ...string) {
	t.Helper()
	requireReadSuccess(t, err)
	if len(items) != len(wantIDs) || (len(items) == 0 && items != nil) {
		t.Fatalf("got %#v, want IDs %v", items, wantIDs)
	}
	for i, id := range wantIDs {
		if items[i].ID != id {
			t.Fatalf("ad %d = %q, want %q", i, items[i].ID, id)
		}
		want, err := store.ByID(t.Context(), []string{id})
		requireReadSuccess(t, err)
		if len(want) != 1 || !reflect.DeepEqual(items[i], want[0]) {
			t.Errorf("ad %q = %+v, ByID returned %+v", id, items[i], want)
		}
	}
}
