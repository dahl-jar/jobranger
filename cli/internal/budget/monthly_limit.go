package budget

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	aiprices "github.com/dahl-jar/jobranger/cli/internal/ai-prices"
	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	amountDecimals = 28
	callName       = "call_usd"
)

func requireAmount(name string, usd *big.Rat) error {
	if usd.Sign() < 0 || usd.Cmp(big.NewRat(config.MaxAmountUSD, 1)) > 0 {
		return fmt.Errorf("%s must be between 0 and %d USD, got %s", name, config.MaxAmountUSD, amountText(usd))
	}
	return nil
}

func amountText(usd *big.Rat) string {
	return strings.TrimSuffix(strings.TrimRight(usd.FloatString(amountDecimals), "0"), ".")
}

func fits(limit *big.Rat, prices Prices, spent, reserved, call *big.Rat) bool {
	total := aiprices.MicroUSD(spent)
	total.Add(total, aiprices.MicroUSD(reserved))
	total.Add(total, aiprices.MicroUSD(call))
	if reserved.Sign() == 0 {
		write := Cost(prices, Tokens{CacheWrite1h: prefixTokens}, singleCall)
		total.Add(total, aiprices.MicroUSD(write))
	}
	return total.Cmp(aiprices.MicroUSD(limit)) < 0
}

func free(prices Prices) bool {
	return prices.Input.Sign() == 0 && prices.Output.Sign() == 0 && prices.CacheRead.Sign() == 0 &&
		prices.CacheWrite5m.Sign() == 0 && prices.CacheWrite1h.Sign() == 0
}

func (store *Store) Allowed(ctx context.Context, limit *big.Rat, prices *Prices, today time.Time, reservedUSD, callUSD *big.Rat) (bool, error) {
	if err := requireAmount("reserved_usd", reservedUSD); err != nil {
		return false, err
	}
	if err := requireAmount(callName, callUSD); err != nil {
		return false, err
	}
	if limit == nil {
		return true, nil
	}
	if prices == nil {
		return false, nil
	}
	if free(*prices) {
		return true, nil
	}
	spent, err := store.monthSpend(ctx, today)
	if err != nil {
		return false, err
	}
	return fits(limit, *prices, spent, reservedUSD, callUSD), nil
}

func ExceedsLimit(limit *big.Rat, prices *Prices, typicalUSD, callUSD *big.Rat) (bool, error) {
	if err := requireAmount(callName, callUSD); err != nil {
		return false, err
	}
	if limit == nil || prices == nil {
		return false, nil
	}
	zero := new(big.Rat)
	return fits(limit, *prices, zero, zero, typicalUSD) && !fits(limit, *prices, zero, zero, callUSD), nil
}
