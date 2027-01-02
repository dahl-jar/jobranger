package aiprices

import (
	"bytes"
	_ "embed"
	"encoding/json/jsontext"
	"fmt"
	"math/big"
	"regexp"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

type Prices struct {
	Input, Output, CacheRead, CacheWrite5m, CacheWrite1h *big.Rat
}

type Spec struct {
	Prices         Prices
	SupportsEffort bool
}

const (
	MicrosPerUSD       = 1_000_000
	TokensPerMillion   = 1_000_000
	readDivisor        = 10
	write5mNumerator   = 5
	write5mDenominator = 4
	write1hMultiplier  = 2
)

//go:embed price_table.json
var priceText string

var (
	table      = readPrices()
	dateSuffix = regexp.MustCompile(`-(?:[0-9]{8}|[0-9]{4}-[0-9]{2}-[0-9]{2})$`)
)

func MicroUSD(usd *big.Rat) *big.Int {
	scaled := new(big.Int).Mul(usd.Num(), big.NewInt(MicrosPerUSD))
	whole, remainder := new(big.Int).DivMod(scaled, usd.Denom(), new(big.Int))
	comparison := remainder.Lsh(remainder, 1).Cmp(usd.Denom())
	if comparison > 0 || comparison == 0 && whole.Bit(0) == 1 {
		whole.Add(whole, big.NewInt(1))
	}
	return whole
}

func readPrices() map[string]Spec {
	document, ok := jsonvalues.ReadDocument([]byte(priceText))
	if !ok {
		panic("invalid embedded prices: root: malformed document")
	}
	if _, err := jsontext.NewDecoder(bytes.NewReader(document)).ReadValue(); err != nil {
		panic(fmt.Sprintf("invalid embedded prices: root: %v", err))
	}
	rows, ok := jsonvalues.ReadFields(document)
	if !ok {
		panic("invalid embedded prices: root: expected object")
	}
	specs := make(map[string]Spec, len(rows))
	for key, row := range rows {
		fields, ok := jsonvalues.ReadFields(row)
		if !ok {
			panic(fmt.Sprintf("invalid embedded prices: %s: expected object", key))
		}
		specs[key] = readSpec(key, fields)
	}
	return specs
}

func readSpec(key string, fields jsonvalues.Fields) Spec {
	for name := range fields {
		switch name {
		case "input", "output", "cache_read", "cache_write_5m", "cache_write_1h", "supports_effort":
		default:
			panic(fmt.Sprintf("invalid embedded prices: %s: %s: unknown field", key, name))
		}
	}
	flag := fields["supports_effort"].Kind()
	if flag != 't' && flag != 'f' {
		panic(fmt.Sprintf("invalid embedded prices: %s: supports_effort: expected boolean", key))
	}
	return Spec{SupportsEffort: flag == 't', Prices: Prices{
		Input:        rate(key, fields, "input"),
		Output:       rate(key, fields, "output"),
		CacheRead:    rate(key, fields, "cache_read"),
		CacheWrite5m: rate(key, fields, "cache_write_5m"),
		CacheWrite1h: rate(key, fields, "cache_write_1h"),
	}}
}

func rate(key string, fields jsonvalues.Fields, name string) *big.Rat {
	raw := fields[name]
	if raw.Kind() != '0' {
		panic(fmt.Sprintf("invalid embedded prices: %s: %s: expected number", key, name))
	}
	amount, ok := new(big.Rat).SetString(string(raw))
	if !ok || amount.Sign() < 0 {
		panic(fmt.Sprintf("invalid embedded prices: %s: %s: expected nonnegative rate", key, name))
	}
	if name == "input" && amount.Sign() == 0 {
		panic(fmt.Sprintf("invalid embedded prices: %s: input: expected positive rate", key))
	}
	return amount
}

func SpecFor(service, id string, override *config.Price) (Spec, bool) {
	switch service {
	case "ollama":
		return Spec{Prices: Prices{Input: new(big.Rat), Output: new(big.Rat), CacheRead: new(big.Rat), CacheWrite5m: new(big.Rat), CacheWrite1h: new(big.Rat)}}, true
	case "anthropic", "openai", "openrouter":
	default:
		return Spec{}, false
	}
	spec, ok := table[service+":"+id]
	if !ok {
		spec, ok = table[service+":"+dateSuffix.ReplaceAllString(id, "")]
	}
	if !ok && override == nil {
		return Spec{}, false
	}
	if !ok {
		spec.Prices = Prices{
			Input: big.NewRat(1, 1), Output: new(big.Rat),
			CacheRead:    big.NewRat(1, readDivisor),
			CacheWrite5m: big.NewRat(write5mNumerator, write5mDenominator),
			CacheWrite1h: big.NewRat(write1hMultiplier, 1),
		}
	}
	input, output := spec.Prices.Input, spec.Prices.Output
	if override != nil {
		input, output = override.InputPerMtok, override.OutputPerMtok
	}
	spec.Prices = spec.Prices.scaled(input, output)
	return spec, true
}

func (prices Prices) scaled(input, output *big.Rat) Prices {
	scale := new(big.Rat).Quo(input, prices.Input)
	return Prices{
		Input:        new(big.Rat).Set(input),
		Output:       new(big.Rat).Set(output),
		CacheRead:    new(big.Rat).Mul(prices.CacheRead, scale),
		CacheWrite5m: new(big.Rat).Mul(prices.CacheWrite5m, scale),
		CacheWrite1h: new(big.Rat).Mul(prices.CacheWrite1h, scale),
	}
}
