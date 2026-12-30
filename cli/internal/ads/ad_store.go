package ads

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

const (
	knownIDsSQL      = "SELECT id FROM ads"
	closedCountSQL   = "SELECT count(*) FROM ads WHERE closed_at >= $since"
	outdatedCountSQL = "SELECT count(*) FROM ads WHERE active = 1 AND assessment_version IS NOT $version"
)

//go:embed queries/ads_by_id.sql
var adsByIDSQL string

//go:embed queries/active_ads.sql
var activeAdsSQL string

//go:embed queries/new_ads.sql
var newAdsSQL string

//go:embed queries/reported_ads.sql
var reportedAdsSQL string

type Store struct {
	db  *database.Database
	now func() time.Time
}

func NewStore(db *database.Database, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, now: now}
}

func (store *Store) readAds(ctx context.Context, query string, arguments ...any) ([]Ad, error) {
	return database.Collect(ctx, store.db, readAd, query, arguments...)
}

func (store *Store) ByID(ctx context.Context, ids []string) ([]Ad, error) {
	items, err := store.readAds(ctx, adsByIDSQL, sql.Named("ids", database.QueryList(ids)))
	if err != nil {
		return nil, fmt.Errorf("read ads by ID: %w", err)
	}
	return items, nil
}

func (store *Store) Active(ctx context.Context) ([]Ad, error) {
	items, err := store.readAds(ctx, activeAdsSQL)
	if err != nil {
		return nil, fmt.Errorf("read active ads: %w", err)
	}
	return items, nil
}

func (store *Store) NewSince(ctx context.Context, since time.Time) ([]Ad, error) {
	items, err := store.readAds(ctx, newAdsSQL, sql.Named("since", database.FormatTime(since)))
	if err != nil {
		return nil, fmt.Errorf("read new ads: %w", err)
	}
	return items, nil
}

func (store *Store) ReportedSince(ctx context.Context, since time.Time) ([]Ad, error) {
	items, err := store.readAds(ctx, reportedAdsSQL, sql.Named("since", database.FormatTime(since)))
	if err != nil {
		return nil, fmt.Errorf("read reported ads: %w", err)
	}
	return items, nil
}

func (store *Store) KnownIDs(ctx context.Context) (map[string]bool, error) {
	ids, err := database.Collect(ctx, store.db, func(rows *sql.Rows) (string, error) {
		var id string
		err := rows.Scan(&id)
		return id, err
	}, knownIDsSQL)
	if err != nil {
		return nil, fmt.Errorf("read known ad IDs: %w", err)
	}
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	return known, nil
}

func (store *Store) ClosedSince(ctx context.Context, since string) (int64, error) {
	var count int64
	if err := store.db.QueryRow(ctx, closedCountSQL, sql.Named("since", since)).Scan(&count); err != nil {
		return 0, fmt.Errorf("count closed ads: %w", err)
	}
	return count, nil
}

func (store *Store) CountOutdated(ctx context.Context, version string) (int64, error) {
	var count int64
	if err := store.db.QueryRow(ctx, outdatedCountSQL, sql.Named("version", version)).Scan(&count); err != nil {
		return 0, fmt.Errorf("count outdated ads: %w", err)
	}
	return count, nil
}
