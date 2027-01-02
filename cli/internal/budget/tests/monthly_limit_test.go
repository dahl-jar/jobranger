package budgettests

import (
	"math/big"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/budget"
	"github.com/dahl-jar/jobranger/cli/internal/config"
)

func checkBoundary(t *testing.T, store *budget.Store, reserved, call, exact, above string) {
	t.Helper()
	prices := fixturePrices(t)

	for _, limit := range []string{exact, above} {
		got, err := store.Allowed(t.Context(), usd(limit), &prices, today(), usd(reserved), usd(call))

		requireSuccess(t, err)
		if got != (limit == above) {
			t.Errorf("limit %s: allowed = %t", limit, got)
		}
	}
}

func TestShouldCountOnlyJanuarySpend(t *testing.T) {
	t.Parallel()
	store, db := newStore(t)
	for _, offset := range []int{-2, -1, 29, 30} {
		seedDay(t, db, offset, 1, 1)
	}

	checkBoundary(t, store, ".1", ".2", "2.3", "2.300001")

	seedDay(t, db, 0, 1, -1)
	seedDay(t, db, 1, 1, 1000001)

	checkBoundary(t, store, ".1", ".2", "1000002.3", "1000002.300001")
}

func TestShouldReserveFirstCacheWrite(t *testing.T) {
	t.Parallel()
	t.Run("should reserve cache_write_usd", func(t *testing.T) {
		t.Parallel()
		store, _ := newStore(t)
		fixture := golden(t)
		write := usd(fixture.CacheWrite.String())
		exact := new(big.Rat).Add(write, usd(".1"))

		checkBoundary(t, store, "0", ".1", exact.FloatString(6), ".216321")
	})
}

func TestShouldRoundEachAmountToEven(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	prices := fixturePrices(t)
	for _, row := range []struct {
		reserved, call, limit string
		want                  bool
	}{
		{".0000005", ".0000005", ".000001", true},
		{".0000015", "0", ".000002", false},
		{".000001", "0", ".0000015", true},
	} {
		got, err := store.Allowed(t.Context(), usd(row.limit), &prices, today(), usd(row.reserved), usd(row.call))

		requireSuccess(t, err)
		if got != row.want {
			t.Errorf("%+v: allowed = %t", row, got)
		}
	}
}

func TestShouldAllowFreeCallsAtZeroLimit(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	paid := fixturePrices(t)
	free := budget.Prices{Input: usd("0"), Output: usd("0"), CacheRead: usd("0"), CacheWrite5m: usd("0"), CacheWrite1h: usd("0")}
	for _, prices := range []*budget.Prices{&paid, nil, &free} {
		for _, limit := range []*big.Rat{usd("0"), nil} {
			got, err := store.Allowed(t.Context(), limit, prices, today(), usd("0"), usd("0"))

			requireSuccess(t, err)
			if got != (limit == nil || prices == &free) {
				t.Errorf("prices %v limit %v: allowed = %t", prices, limit, got)
			}
		}
	}
}

func TestShouldValidateAmountsBeforeLimits(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	const message = " must be between 0 and 1000000 USD, got "
	check := func(got bool, err error, want string) {
		t.Helper()
		if got || err == nil || err.Error() != want {
			t.Errorf("got %t, %v, want false, %s", got, err, want)
		}
	}

	got, err := store.Allowed(t.Context(), nil, nil, today(), usd("-1"), usd("-1"))

	check(got, err, "reserved_usd"+message+"-1")

	got, err = store.Allowed(t.Context(), nil, nil, today(), usd("0"), usd("1000001"))

	check(got, err, "call_usd"+message+"1000001")

	got, err = budget.ExceedsLimit(nil, nil, usd("0"), usd("-1"))

	check(got, err, "call_usd"+message+"-1")
}

func TestShouldFlagOnlyOversizedCalls(t *testing.T) {
	t.Parallel()
	prices := fixturePrices(t)
	limit := usd(".143187")
	for _, row := range []struct {
		limit  *big.Rat
		prices *budget.Prices
		call   string
		want   bool
	}{
		{limit, &prices, ".026867", true},
		{limit, &prices, ".026866", false},
		{usd(".143186"), &prices, ".026867", false},
		{nil, &prices, ".026867", false},
		{limit, nil, ".026867", false},
	} {
		got, err := budget.ExceedsLimit(row.limit, row.prices, usd(".026866"), usd(row.call))

		requireSuccess(t, err)
		if got != row.want {
			t.Errorf("%+v: exceeds = %t", row, got)
		}
	}
}

func TestShouldAcceptMaximumCallAmount(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	maximum := big.NewRat(config.MaxAmountUSD, 1)

	allowed, err := store.Allowed(t.Context(), nil, nil, today(), usd("0"), maximum)

	requireSuccess(t, err)
	if !allowed {
		t.Fatal("maximum call amount refused without a limit")
	}
}
