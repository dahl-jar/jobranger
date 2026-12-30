package ads

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"slices"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

const (
	descriptionMaxAttempts = 3
	alwaysIncludedRole     = "general_software"
	errorLabel             = "error"
)

var (
	//go:embed queries/pending_descriptions.sql
	pendingDescriptionsSQL string

	//go:embed queries/missing_application_links.sql
	missingApplicationLinksSQL string

	//go:embed queries/due_application_links.sql
	dueApplicationLinksSQL string

	//go:embed queries/pending_classifications.sql
	pendingClassificationsSQL string

	//go:embed queries/exhausted_classifications.sql
	exhaustedClassificationsSQL string

	//go:embed queries/outdated_classifications.sql
	outdatedClassificationsSQL string
)

func targetLists(targets config.Targets) (labels, roles string) {
	var selected []string
	for _, level := range []string{"junior", "mid", "senior", "lead", "none"} {
		if slices.Contains(targets.Limits.Levels, level) {
			selected = append(selected, level)
		}
	}
	if slices.Contains(targets.Limits.Levels, "none") {
		selected = append(selected, errorLabel)
	}
	return database.QueryList(selected), database.QueryList(append([]string{alwaysIncludedRole}, targets.Subfields...))
}

func (store *Store) PendingDescriptions(ctx context.Context, skipLabels []string) ([]Ad, error) {
	items, err := store.readAds(ctx, pendingDescriptionsSQL,
		sql.Named("labels", database.QueryList(skipLabels)),
		sql.Named("attempts", descriptionMaxAttempts),
	)
	if err != nil {
		return nil, fmt.Errorf("read pending descriptions: %w", err)
	}
	return items, nil
}

func (store *Store) readLinks(ctx context.Context, limit int, targets config.Targets, query string, arguments ...any) ([]Ad, error) {
	labels, roles := targetLists(targets)
	arguments = append(arguments,
		sql.Named("target_labels", labels),
		sql.Named("target_roles", roles),
		sql.Named("hide_masters", targets.Limits.HideMasters),
		sql.Named("limit", limit),
	)
	return store.readAds(ctx, query, arguments...)
}

func (store *Store) PendingApplyURLs(ctx context.Context, source string, limit int, targets config.Targets) ([]Ad, error) {
	items, err := store.readLinks(ctx, limit, targets, missingApplicationLinksSQL,
		sql.Named("source", source),
		sql.Named("attempts", descriptionMaxAttempts),
	)
	if err != nil {
		return nil, fmt.Errorf("read pending apply URLs: %w", err)
	}
	return items, nil
}

func (store *Store) PendingApplyChecks(ctx context.Context, asOf, recheckBefore time.Time, limit int, targets config.Targets) ([]Ad, error) {
	items, err := store.readLinks(ctx, limit, targets, dueApplicationLinksSQL,
		sql.Named("as_of", database.FormatDate(asOf)),
		sql.Named("recheck_before", database.FormatTime(recheckBefore)),
	)
	if err != nil {
		return nil, fmt.Errorf("read pending apply checks: %w", err)
	}
	return items, nil
}

func (store *Store) PendingClassifications(ctx context.Context, maxAttempts int) ([]Ad, error) {
	items, err := store.readAds(ctx, pendingClassificationsSQL,
		sql.Named("attempts", maxAttempts),
	)
	if err != nil {
		return nil, fmt.Errorf("read pending classifications: %w", err)
	}
	return items, nil
}

func (store *Store) ExhaustedClassifications(ctx context.Context, maxAttempts int, version string) ([]Ad, error) {
	items, err := store.readAds(ctx, exhaustedClassificationsSQL,
		sql.Named("attempts", maxAttempts),
		sql.Named("version", version),
	)
	if err != nil {
		return nil, fmt.Errorf("read exhausted classifications: %w", err)
	}
	return items, nil
}

func (store *Store) OutdatedClassifications(ctx context.Context, version string) ([]Ad, error) {
	items, err := store.readAds(ctx, outdatedClassificationsSQL,
		sql.Named("version", version),
	)
	if err != nil {
		return nil, fmt.Errorf("read outdated classifications: %w", err)
	}
	return items, nil
}
