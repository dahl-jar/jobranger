package budgettests

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/budget"
	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func today() time.Time {
	return time.Date(2027, time.January, 2, 0, 30, 0, 0, time.FixedZone("CET", 3600))
}

func requireSuccess(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newStore(t *testing.T) (*budget.Store, *database.Database) {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "usage.db"), nil)
	requireSuccess(t, err)
	t.Cleanup(func() { requireSuccess(t, db.Close()) })
	return budget.NewStore(db), db
}

func seedDay(t *testing.T, db *database.Database, offset, ads int, cost float64) {
	t.Helper()
	day := database.FormatDate(today().AddDate(0, 0, offset))
	_, err := db.Exec(t.Context(), "INSERT INTO usage_days (day, ads_checked, cost_usd) VALUES (?, ?, ?)", day, ads, cost)
	requireSuccess(t, err)
}

type totals struct {
	calls, input, output int
	cost                 float64
	read, checked        int
}

func checkDay(t *testing.T, db *database.Database, want totals) {
	t.Helper()
	var got totals
	var day string
	var count int
	row := db.QueryRow(t.Context(), "SELECT COUNT(*) OVER (), day, calls, input_tokens, output_tokens, cost_usd, ads_read, ads_checked FROM usage_days")
	requireSuccess(t, row.Scan(&count, &day, &got.calls, &got.input, &got.output, &got.cost, &got.read, &got.checked))
	if count != 1 || day != "2027-01-02" || got != want {
		t.Fatalf("%d rows, %s: %+v, want %+v", count, day, got, want)
	}
}

func TestShouldCombineCallsOnLocalDate(t *testing.T) {
	t.Parallel()
	t.Run("should combine openrouter_completion", func(t *testing.T) {
		t.Parallel()
		var reply struct {
			Usage struct {
				Prompt     int64 `json:"prompt_tokens"`
				Completion int64 `json:"completion_tokens"`
				Cost       json.Number
				Details    struct {
					Cached int64 `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
			}
		}
		readFixture(t, "../../../../messages/fixtures/cli/providers/openrouter_completion.json", &reply)
		usage := reply.Usage
		tokens := budget.Tokens{Input: usage.Prompt - usage.Details.Cached, CacheRead: usage.Details.Cached, Output: usage.Completion}
		spend := budget.Spend{Day: today(), Tokens: tokens, CostUSD: usd(usage.Cost.String())}
		store, db := newStore(t)

		for range 2 {
			err := store.Record(t.Context(), spend)

			requireSuccess(t, err)
		}

		checkDay(t, db, totals{2, 6000, 800, .0084, 0, 2})
	})
}

func TestShouldKeepReadsBesideCalls(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	ctx := t.Context()
	spend := budget.Spend{Day: today(), Tokens: allTokens(), CostUSD: usd(".7")}

	err := store.RecordRead(ctx, today(), 0)

	requireSuccess(t, err)
	checkDay(t, db, totals{})

	err = store.RecordRead(ctx, today(), 2)

	requireSuccess(t, err)

	err = store.Record(ctx, spend)

	requireSuccess(t, err)

	err = store.RecordRead(ctx, today(), 3)

	requireSuccess(t, err)
	checkDay(t, db, totals{1, 10, 5, .7, 5, 1})
}

func TestShouldRejectInvalidSpend(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)

	for _, cost := range []string{"-1", "1e400"} {
		err := store.Record(t.Context(), budget.Spend{Day: today(), CostUSD: usd(cost)})

		if !errors.Is(err, budget.ErrInvalidCost) {
			t.Errorf("%s: %v", cost, err)
		}
	}
	var count int
	row := db.QueryRow(t.Context(), "SELECT COUNT(*) FROM usage_days")
	requireSuccess(t, row.Scan(&count))
	if count != 0 {
		t.Fatalf("rows = %d", count)
	}
}

func TestShouldReservePromptPlusOutput(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	prompt := promptPrices()

	got, err := store.EstimateCallCost(t.Context(), prompt, 4001, 4096, today())

	requireSuccess(t, err)
	checkUSD(t, got, ".04496")

	prices := fixturePrices(t)

	got, err = store.EstimateCallCost(t.Context(), prices, 0, 0, today())

	requireSuccess(t, err)
	checkUSD(t, got, ".026866")
}

func TestShouldUseFourteenLocalDates(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	seedDay(t, db, -14, 1, 9)
	seedDay(t, db, -13, 0, 5)
	seedDay(t, db, -1, 2, 1)
	seedDay(t, db, 0, 3, 2)
	seedDay(t, db, 1, 1, 9)
	prompt := promptPrices()

	for _, mode := range []bool{single, batch} {
		got, err := store.EstimateAdCost(t.Context(), prompt, mode, today())

		requireSuccess(t, err)
		checkUSD(t, got, ".60")
	}

	got, err := store.EstimateCallCost(t.Context(), prompt, 4001, 4096, today())

	requireSuccess(t, err)
	checkUSD(t, got, ".60")
}

func TestShouldCountOldestLocalDate(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	prices := fixturePrices(t)
	seedDay(t, db, -13, 1, .12345678901234567)

	got, err := store.EstimateAdCost(t.Context(), prices, single, today())

	requireSuccess(t, err)
	checkUSD(t, got, ".123456789012346")
}

func TestShouldClampDailySpend(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	prices := fixturePrices(t)
	seedDay(t, db, 0, 1, -1)
	seedDay(t, db, -1, 1, 1000001)

	got, err := store.EstimateAdCost(t.Context(), prices, single, today())

	requireSuccess(t, err)
	checkUSD(t, got, "500000")
}

func TestShouldReturnStorageFailures(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	requireSuccess(t, db.Close())
	ctx := t.Context()
	prices := fixturePrices(t)
	check := func(operation string, err error) {
		t.Helper()
		const closed = "sql: database is closed"
		if cause := errors.Unwrap(err); cause == nil || cause.Error() != closed || err.Error() != operation+": "+closed {
			t.Errorf("%s: %v", operation, err)
		}
	}

	err := store.Record(ctx, budget.Spend{Day: today(), CostUSD: usd(".1")})

	check("record usage for 2027-01-02", err)

	err = store.RecordRead(ctx, today(), 1)

	check("record usage for 2027-01-02", err)

	allowed, err := store.Allowed(ctx, usd("1"), &prices, today(), usd("0"), usd(".1"))

	check("read monthly spend", err)
	if allowed {
		t.Error("allowed without monthly spend")
	}

	ad, err := store.EstimateAdCost(ctx, prices, single, today())

	check("read recent usage", err)

	call, err := store.EstimateCallCost(ctx, prices, 4001, 4096, today())

	check("read recent usage", err)
	if ad != nil || call != nil {
		t.Errorf("estimates = %v, %v", ad, call)
	}
}

func TestShouldRecordZeroCostCall(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	spend := budget.Spend{Day: today(), CostUSD: usd("0")}

	err := store.Record(t.Context(), spend)

	requireSuccess(t, err)
	checkDay(t, db, totals{calls: 1, checked: 1})
}
