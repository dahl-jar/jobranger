package budget

import (
	"fmt"
	"math/big"
)

type Recheck struct {
	OutdatedAds int
	CostUSD     *big.Rat
}

const (
	prefixTokens        = 5816
	adTokens            = 1065
	answerTokens        = 1040
	recheckAdTokens     = 2000
	recheckAnswerTokens = 1600
)

func adCost(prices Prices, batch bool) *big.Rat {
	tokens := Tokens{Input: adTokens, Output: answerTokens}
	if batch {
		tokens.CacheWrite1h = prefixTokens
	} else {
		tokens.CacheRead = prefixTokens
	}
	return Cost(prices, tokens, batch)
}

func EstimateDailyCost(prices *Prices, dailyAds *big.Rat, batch bool) *big.Rat {
	if prices == nil {
		return nil
	}
	return new(big.Rat).Mul(dailyAds, adCost(*prices, batch))
}

func TypicalPromptUnits(systemUnits int64) int64 {
	return systemUnits + adTokens*unitsPerToken
}

func EstimateRecheck(outdatedAds, systemUnits int, prices *Prices) (Recheck, error) {
	if systemUnits < 0 {
		return Recheck{}, fmt.Errorf("system_chars must be zero or more, got %d", systemUnits)
	}
	if outdatedAds == 0 {
		return Recheck{CostUSD: new(big.Rat)}, nil
	}
	if prices == nil {
		return Recheck{OutdatedAds: outdatedAds}, nil
	}
	count := int64(outdatedAds)
	prefix := int64(systemUnits) / unitsPerToken
	tokens := Tokens{
		Input:        count * recheckAdTokens,
		Output:       count * recheckAnswerTokens,
		CacheWrite5m: prefix,
		CacheRead:    prefix * (count - 1),
	}
	return Recheck{OutdatedAds: outdatedAds, CostUSD: Cost(*prices, tokens, singleCall)}, nil
}
