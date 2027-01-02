package budget

import (
	"math/big"

	aiprices "github.com/dahl-jar/jobranger/cli/internal/ai-prices"
)

type Prices struct {
	Input, Output, CacheRead, CacheWrite5m, CacheWrite1h *big.Rat
}

type Tokens struct {
	Input, CacheWrite5m, CacheWrite1h, CacheRead, Output int64
}

const (
	batchDivisor  = 2
	unitsPerToken = 2
	singleCall    = false
)

func Cost(prices Prices, tokens Tokens, batch bool) *big.Rat {
	total := new(big.Rat)
	charge := func(rate *big.Rat, count int64) {
		total.Add(total, new(big.Rat).Mul(rate, big.NewRat(count, 1)))
	}
	charge(prices.Input, tokens.Input)
	charge(prices.Output, tokens.Output)
	charge(prices.CacheRead, tokens.CacheRead)
	charge(prices.CacheWrite5m, tokens.CacheWrite5m)
	charge(prices.CacheWrite1h, tokens.CacheWrite1h)
	divisor := int64(aiprices.TokensPerMillion)
	if batch {
		divisor *= batchDivisor
	}
	return total.Quo(total, big.NewRat(divisor, 1))
}

func LostCallCost(prices Prices, promptUnits int64) *big.Rat {
	return Cost(prices, Tokens{Input: promptUnits / unitsPerToken}, singleCall)
}
