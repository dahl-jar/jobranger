package ads

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
)

const (
	ExpiredStatus      = "expired"
	ActiveStatus       = "active"
	UnknownStatus      = "unknown"
	BlockedStatus      = "blocked"
	SkippedStatus      = "skipped"
	bumpDescriptionSQL = "UPDATE ads SET description_attempts = description_attempts + 1 WHERE id = $id"
	setDescriptionSQL  = "UPDATE ads SET description = $text, apply_url = COALESCE($apply_url, apply_url) WHERE id = $id"
	setApplyStatusSQL  = "UPDATE ads SET apply_status = $status, apply_checked_at = $at WHERE id = $id"
	bumpLabelSQL       = "UPDATE ads SET label_attempts = label_attempts + 1 WHERE id = $id"
	markReportedSQL    = "UPDATE ads SET reported_at = $at WHERE id = $id"
)

//go:embed queries/insert_ad.sql
var insertAdSQL string

//go:embed queries/expire_application.sql
var expireApplicationSQL string

//go:embed queries/classify_ad.sql
var classifyAdSQL string

//go:embed queries/set_label.sql
var setLabelSQL string

//go:embed queries/reset_unassessed_ads.sql
var resetUnassessedAdsSQL string

func (store *Store) Upsert(ctx context.Context, ad Ad) (bool, error) {
	changed, err := store.db.Exec(ctx, insertAdSQL,
		sql.Named("id", ad.ID),
		sql.Named("source", ad.Source),
		sql.Named("source_id", ad.SourceID),
		sql.Named("title", ad.Title),
		sql.Named("company", ad.Company),
		sql.Named("location", ad.Location),
		sql.Named("published", ad.Published),
		sql.Named("deadline", ad.Deadline),
		sql.Named("url", ad.URL),
		sql.Named("description", ad.Description),
		sql.Named("label", ad.Label),
		sql.Named("summary", ad.Summary),
		sql.Named("requires_master", ad.RequiresMaster),
		sql.Named("is_programming_job", ad.IsProgrammingJob),
		sql.Named("display_title", ad.DisplayTitle),
		sql.Named("role_type", ad.RoleType),
		sql.Named("technologies", database.FormatList(ad.Technologies)),
		sql.Named("requirements", database.FormatList(ad.Requirements)),
		sql.Named("assessment", ad.Assessment),
		sql.Named("apply_url", ad.ApplyURL),
		sql.Named("apply_status", ad.ApplyStatus),
		sql.Named("apply_checked_at", ad.ApplyCheckedAt),
		sql.Named("republished", ad.Republished),
		sql.Named("assessment_version", ad.AssessmentVersion),
		sql.Named("dedup_key", DuplicateKey(ad.Company, ad.Title)),
		sql.Named("first_seen", database.FormatTime(store.now())),
	)
	if err != nil {
		return false, fmt.Errorf("save ad %s: %w", ad.ID, err)
	}
	return changed == 1, nil
}

func (store *Store) BumpDescriptionAttempts(ctx context.Context, adID string) error {
	_, err := store.db.Exec(ctx, bumpDescriptionSQL, sql.Named("id", adID))
	if err != nil {
		return fmt.Errorf("bump description attempts %s: %w", adID, err)
	}
	return nil
}

func (store *Store) SetDescription(ctx context.Context, adID, text string, applyURL *string) error {
	_, err := store.db.Exec(ctx, setDescriptionSQL, sql.Named("text", text), sql.Named("apply_url", applyURL), sql.Named("id", adID))
	if err != nil {
		return fmt.Errorf("set description %s: %w", adID, err)
	}
	return nil
}

func (store *Store) SetApplyStatus(ctx context.Context, adID, status string, checkedAt time.Time) error {
	query := setApplyStatusSQL
	if status == ExpiredStatus {
		query = expireApplicationSQL
	}
	_, err := store.db.Exec(ctx, query, sql.Named("status", status), sql.Named("at", database.FormatTime(checkedAt)), sql.Named("id", adID))
	if err != nil {
		return fmt.Errorf("set apply status %s: %w", adID, err)
	}
	return nil
}

func (store *Store) SetClassification(ctx context.Context, adID string, classification Classification, version string) error {
	_, err := store.db.Exec(ctx, classifyAdSQL,
		sql.Named("label", classification.Label),
		sql.Named("summary", classification.Summary),
		sql.Named("requires_master", classification.RequiresMaster),
		sql.Named("is_programming_job", classification.IsProgrammingJob),
		sql.Named("display_title", classification.DisplayTitle),
		sql.Named("role_type", classification.RoleType),
		sql.Named("technologies", database.FormatList(classification.Technologies)),
		sql.Named("requirements", database.FormatList(classification.Requirements)),
		sql.Named("assessment", classification.Assessment),
		sql.Named("version", version),
		sql.Named("id", adID),
		sql.Named("at", database.FormatTime(store.now())),
	)
	if err != nil {
		return fmt.Errorf("set classification %s: %w", adID, err)
	}
	return nil
}

func (store *Store) SetLabel(ctx context.Context, adID, label, version string) error {
	_, err := store.db.Exec(ctx, setLabelSQL, sql.Named("label", label), sql.Named("version", version), sql.Named("id", adID))
	if err != nil {
		return fmt.Errorf("set label %s: %w", adID, err)
	}
	return nil
}

func (store *Store) ResetUnassessed(ctx context.Context, version string) error {
	_, err := store.db.Exec(ctx, resetUnassessedAdsSQL, sql.Named("version", version), sql.Named("error_label", jobroles.ErrorLabel))
	if err != nil {
		return fmt.Errorf("reset unassessed ads: %w", err)
	}
	return nil
}

func (store *Store) BumpLabelAttempts(ctx context.Context, adIDs []string) error {
	return store.updateEach(ctx, "bump label attempts", bumpLabelSQL, adIDs)
}

func (store *Store) MarkReported(ctx context.Context, adIDs []string, at time.Time) error {
	return store.updateEach(ctx, "mark reported", markReportedSQL, adIDs, sql.Named("at", database.FormatTime(at)))
}

func (store *Store) updateEach(ctx context.Context, operation, query string, adIDs []string, arguments ...any) error {
	var failedID string
	idIndex := len(arguments)
	arguments = append(arguments, nil)
	err := store.db.InTransaction(ctx, func(ctx context.Context, transaction *sql.Tx) error {
		for _, id := range adIDs {
			arguments[idIndex] = sql.Named("id", id)
			if _, err := transaction.ExecContext(ctx, query, arguments...); err != nil {
				failedID = " " + id
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s%s: %w", operation, failedID, err)
	}
	return nil
}

//go:embed queries/update_ad.sql
var updateAdSQL string

func (store *Store) Update(ctx context.Context, ad Ad) error {
	_, err := store.db.Exec(ctx, updateAdSQL,
		sql.Named("id", ad.ID),
		sql.Named("title", ad.Title),
		sql.Named("company", ad.Company),
		sql.Named("location", ad.Location),
		sql.Named("description", ad.Description),
		sql.Named("deadline", ad.Deadline),
		sql.Named("url", ad.URL),
		sql.Named("apply_url", ad.ApplyURL),
		sql.Named("dedup_key", DuplicateKey(ad.Company, ad.Title)),
	)
	if err != nil {
		return fmt.Errorf("update ad %s: %w", ad.ID, err)
	}
	return nil
}
