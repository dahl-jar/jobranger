package budgettests

import (
	"math/big"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/budget"
)

const (
	single = false
	batch  = true
)

func usd(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return value
}

func checkUSD(t *testing.T, got *big.Rat, want string) {
	t.Helper()
	if got == nil || got.Cmp(usd(want)) != 0 {
		t.Fatalf("cost = %v, want %s", got, want)
	}
}

func promptPrices() budget.Prices {
	return budget.Prices{Input: usd("2"), Output: usd("10"), CacheRead: usd(".1"), CacheWrite5m: usd("2.5"), CacheWrite1h: usd("4")}
}

func allTokens() budget.Tokens {
	return budget.Tokens{Input: 1, CacheWrite5m: 2, CacheWrite1h: 3, CacheRead: 4, Output: 5}
}

func TestShouldPriceEveryTokenGroup(t *testing.T) {
	t.Parallel()
	data := golden(t)
	prices := data.Prices.rates()
	want := data.Prices.rates()
	tokens := allTokens()

	standard := budget.Cost(prices, tokens, single)
	discounted := budget.Cost(prices, tokens, batch)

	checkUSD(t, standard, ".000149")
	checkUSD(t, discounted, ".0000745")
	if prices.Input.Cmp(want.Input) != 0 || prices.Output.Cmp(want.Output) != 0 ||
		prices.CacheRead.Cmp(want.CacheRead) != 0 || prices.CacheWrite5m.Cmp(want.CacheWrite5m) != 0 ||
		prices.CacheWrite1h.Cmp(want.CacheWrite1h) != 0 {
		t.Fatal("prices changed")
	}
}

func TestShouldChargeOnlyLostPrompt(t *testing.T) {
	t.Parallel()
	prices := promptPrices()

	cost := budget.LostCallCost(prices, 4001)

	checkUSD(t, cost, ".004")
}
