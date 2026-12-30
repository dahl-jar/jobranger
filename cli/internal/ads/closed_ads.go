package ads

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"slices"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

//go:embed queries/remove_ad.sql
var removeAdSQL string

//go:embed queries/remove_missing_source_ads.sql
var removeMissingSourceAdsSQL string

//go:embed queries/remove_missing_finn_ads.sql
var removeMissingFinnAdsSQL string

//go:embed queries/reopen_listed_ads.sql
var reopenListedAdsSQL string

//go:embed queries/close_past_deadlines.sql
var closePastDeadlinesSQL string

const (
	reopenAdSQL = "UPDATE ads SET active = 1, closed_at = NULL, closed_reason = NULL WHERE id = $id AND active = 0"
	unlistAdSQL = "UPDATE ads SET category_listed = 0 WHERE id = $id"
	listAdSQL   = "UPDATE ads SET category_listed = 1 WHERE id = $id"
)

func (store *Store) MarkRemoved(ctx context.Context, adID string) error {
	_, err := store.db.Exec(ctx, removeAdSQL, sql.Named("now", database.FormatTime(store.now())), sql.Named("id", adID))
	if err != nil {
		return fmt.Errorf("mark removed %s: %w", adID, err)
	}
	return nil
}

func (store *Store) Reopen(ctx context.Context, adID string) error {
	if _, err := store.db.Exec(ctx, reopenAdSQL, sql.Named("id", adID)); err != nil {
		return fmt.Errorf("reopen ad %s: %w", adID, err)
	}
	return nil
}

func (store *Store) MarkCategoryUnlisted(ctx context.Context, adIDs []string) error {
	return store.updateEach(ctx, "mark category unlisted", unlistAdSQL, adIDs)
}

func (store *Store) SyncSourceActive(ctx context.Context, source string, activeIDs []string) error {
	listed := database.QueryList(activeIDs)
	err := store.db.InTransaction(ctx, func(ctx context.Context, transaction *sql.Tx) error {
		return store.syncListings(ctx, transaction, listed, removeMissingSourceAdsSQL, sql.Named("source", source))
	})
	if err != nil {
		return fmt.Errorf("sync source ads: %w", err)
	}
	return nil
}

func (store *Store) SyncFinnActive(ctx context.Context, categoryIDs, recentIDs []string, windowStart *time.Time) error {
	listed := database.QueryList(slices.Concat(categoryIDs, recentIDs))
	var window any
	if windowStart != nil {
		window = database.FormatTime(*windowStart)
	}
	var failedID string
	err := store.db.InTransaction(ctx, func(ctx context.Context, transaction *sql.Tx) error {
		for _, adID := range categoryIDs {
			if _, err := transaction.ExecContext(ctx, listAdSQL, sql.Named("id", adID)); err != nil {
				failedID = " " + adID
				return err
			}
		}
		return store.syncListings(ctx, transaction, listed, removeMissingFinnAdsSQL, sql.Named("window", window))
	})
	if err != nil {
		return fmt.Errorf("sync finn ads%s: %w", failedID, err)
	}
	return nil
}

func (store *Store) syncListings(ctx context.Context, transaction *sql.Tx, listed, removeSQL string, filter sql.NamedArg) error {
	membership := sql.Named("listed", listed)
	now := sql.Named("now", database.FormatTime(store.now()))
	if _, err := transaction.ExecContext(ctx, removeSQL, now, filter, membership); err != nil {
		return err
	}
	_, err := transaction.ExecContext(ctx, reopenListedAdsSQL, membership)
	return err
}

func (store *Store) ClosePastDeadline(ctx context.Context, asOf time.Time) (int64, error) {
	count, err := store.db.Exec(ctx, closePastDeadlinesSQL, sql.Named("as_of", database.FormatDate(asOf)))
	if err != nil {
		return count, fmt.Errorf("close past deadlines: %w", err)
	}
	return count, nil
}
