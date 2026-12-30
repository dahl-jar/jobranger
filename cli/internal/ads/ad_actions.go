package ads

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

type Action string

const (
	Applied    Action = "applied"
	Skipped    Action = "skipped"
	NotForMe   Action = "not_for_me"
	ShowAnyway Action = "show_anyway"
)

type UnknownActionError struct{ AdID, Action string }

func (err *UnknownActionError) Error() string {
	return fmt.Sprintf("unknown ad action %q for %q", err.Action, err.AdID)
}

const adActionsSQL = "SELECT ad_id, action FROM ad_actions"

//go:embed queries/reportable_ads.sql
var reportableAdsSQL string

type adAction struct {
	id     string
	action Action
}

func readAction(rows *sql.Rows) (adAction, error) {
	var mark adAction
	if err := rows.Scan(&mark.id, &mark.action); err != nil {
		return adAction{}, err
	}
	switch mark.action {
	case Applied, Skipped, NotForMe, ShowAnyway:
		return mark, nil
	default:
		return adAction{}, &UnknownActionError{AdID: mark.id, Action: string(mark.action)}
	}
}

func (store *Store) actions(ctx context.Context) (map[string]map[Action]bool, error) {
	marks, err := database.Collect(ctx, store.db, readAction, adActionsSQL)
	if err != nil {
		return nil, err
	}
	grouped := make(map[string]map[Action]bool)
	for _, mark := range marks {
		if grouped[mark.id] == nil {
			grouped[mark.id] = make(map[Action]bool)
		}
		grouped[mark.id][mark.action] = true
	}
	return grouped, nil
}

func (store *Store) ShownAnyway(ctx context.Context) (map[string]bool, error) {
	actions, err := store.actions(ctx)
	if err != nil {
		return nil, fmt.Errorf("read ads shown anyway: %w", err)
	}
	shown := make(map[string]bool)
	for id, marks := range actions {
		if marks[ShowAnyway] {
			shown[id] = true
		}
	}
	return shown, nil
}

func (store *Store) keepReportable(ctx context.Context, items []Ad, include func(Ad) bool) ([]Ad, error) {
	actions, err := store.actions(ctx)
	if err != nil {
		return nil, err
	}
	var kept []Ad
	for _, ad := range items {
		marks := actions[ad.ID]
		if marks[Applied] || marks[Skipped] || marks[NotForMe] {
			continue
		}
		if marks[ShowAnyway] || include(ad) {
			kept = append(kept, ad)
		}
	}
	return kept, nil
}

func (store *Store) KeepReportable(ctx context.Context, items []Ad, include func(Ad) bool) ([]Ad, error) {
	kept, err := store.keepReportable(ctx, items, include)
	if err != nil {
		return nil, fmt.Errorf("keep reportable ads: %w", err)
	}
	return kept, nil
}

func (store *Store) Reportable(ctx context.Context, asOf time.Time, include func(Ad) bool) ([]Ad, error) {
	items, err := store.readAds(ctx, reportableAdsSQL, sql.Named("as_of", database.FormatDate(asOf)))
	if err != nil {
		return nil, fmt.Errorf("read reportable ads: %w", err)
	}
	kept, err := store.keepReportable(ctx, items, include)
	if err != nil {
		return nil, fmt.Errorf("read reportable ads: %w", err)
	}
	return kept, nil
}
