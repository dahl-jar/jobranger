package budgettests

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/budget"
)

type priceFields map[string]json.Number

func (fields priceFields) rates() budget.Prices {
	return budget.Prices{Input: usd(fields["input"].String()), Output: usd(fields["output"].String()), CacheRead: usd(fields["cache_read"].String()), CacheWrite5m: usd(fields["cache_write_5m"].String()), CacheWrite1h: usd(fields["cache_write_1h"].String())}
}

type estimates struct {
	Prices     priceFields
	CacheWrite json.Number            `json:"cache_write_usd"`
	AdCost     map[string]json.Number `json:"ad_cost_usd"`
	Recheck    struct {
		Prices priceFields
		Ads    json.Number
		Units  json.Number `json:"system_chars"`
		Cost   json.Number `json:"cost_usd"`
	}
}

func readFixture(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func golden(t *testing.T) estimates {
	t.Helper()
	var result estimates
	readFixture(t, "../../../../dotnet/cli/tests/Jobranger.Cli.Tests/Golden/Budget/estimates.json", &result)
	return result
}

func fixturePrices(t *testing.T) budget.Prices {
	t.Helper()
	return golden(t).Prices.rates()
}

func TestShouldEstimateDailySpend(t *testing.T) {
	t.Parallel()
	data := golden(t)
	prices := data.Prices.rates()
	for _, row := range []struct {
		id    string
		batch bool
		nine  string
	}{{"single", single, ".241794"}, {"batch", batch, ".618165"}} {
		t.Run("should price ad_cost_usd."+row.id, func(t *testing.T) {
			t.Parallel()

			one := budget.EstimateDailyCost(&prices, usd("1"), row.batch)
			nine := budget.EstimateDailyCost(&prices, usd("9"), row.batch)

			checkUSD(t, one, data.AdCost[row.id].String())
			checkUSD(t, nine, row.nine)
		})
	}

	unknown := budget.EstimateDailyCost(nil, usd("1"), single)

	if unknown != nil {
		t.Fatal("expected unknown cost")
	}
}

func TestShouldPriceOnePrefixPerRecheckGroup(t *testing.T) {
	t.Parallel()
	t.Run("should match recheck.cost_usd", func(t *testing.T) {
		t.Parallel()
		fixture := golden(t)
		data := fixture.Recheck
		prices := data.Prices.rates()
		ads, err := data.Ads.Int64()
		if err != nil {
			t.Fatal(err)
		}
		units, err := data.Units.Int64()
		if err != nil {
			t.Fatal(err)
		}

		got, err := budget.EstimateRecheck(int(ads), int(units), &prices)

		if err != nil || got.OutdatedAds != 3 {
			t.Fatalf("recheck = %v, %v", got, err)
		}
		checkUSD(t, got.CostUSD, data.Cost.String())
	})
}

func TestShouldDistinguishUnknownCostFromZero(t *testing.T) {
	t.Parallel()

	unknown, err := budget.EstimateRecheck(3, 4001, nil)

	if err != nil || unknown.OutdatedAds != 3 || unknown.CostUSD != nil {
		t.Fatalf("unknown = %v, %v", unknown, err)
	}

	empty, err := budget.EstimateRecheck(0, 4001, nil)

	if err != nil || empty.OutdatedAds != 0 {
		t.Fatalf("empty = %v, %v", empty, err)
	}
	checkUSD(t, empty.CostUSD, "0")
}

func TestShouldRejectNegativeSystemLength(t *testing.T) {
	t.Parallel()

	_, err := budget.EstimateRecheck(0, -1, nil)

	if err == nil || err.Error() != "system_chars must be zero or more, got -1" {
		t.Fatalf("error = %v", err)
	}
}

func TestShouldIncludeTypicalAdLength(t *testing.T) {
	t.Parallel()

	got := budget.TypicalPromptUnits(4001)

	if got != 6131 {
		t.Fatalf("units = %d", got)
	}
}

func TestShouldAcceptZeroSystemUnits(t *testing.T) {
	t.Parallel()

	estimate, err := budget.EstimateRecheck(1, 0, nil)

	requireSuccess(t, err)
	if estimate.OutdatedAds != 1 {
		t.Fatalf("outdated ads = %d, want 1", estimate.OutdatedAds)
	}
}
