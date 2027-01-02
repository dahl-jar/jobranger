package aipricestests

import (
	"math/big"
	"testing"

	aiprices "github.com/dahl-jar/jobranger/cli/internal/ai-prices"
	"github.com/dahl-jar/jobranger/cli/internal/config"
)

type rates [5]string

const (
	effort   = true
	noEffort = false
)

func amounts(input, output int64) *config.Price {
	return &config.Price{InputPerMtok: big.NewRat(input, 1), OutputPerMtok: big.NewRat(output, 1)}
}

func checkSpec(t *testing.T, service, id string, spec aiprices.Spec, ok bool, want rates, wantEffort bool) {
	t.Helper()
	if !ok || spec.SupportsEffort != wantEffort {
		t.Fatalf("SpecFor(%q,%q): ok=%t effort=%t, want ok=true effort=%t", service, id, ok, spec.SupportsEffort, wantEffort)
	}
	prices := spec.Prices
	got := rates{prices.Input.RatString(), prices.Output.RatString(), prices.CacheRead.RatString(), prices.CacheWrite5m.RatString(), prices.CacheWrite1h.RatString()}
	if got != want {
		t.Errorf("SpecFor(%q,%q): rates %v, want %v", service, id, got, want)
	}
}

func TestShouldReturnPublishedPrices(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, id    string
		want           rates
		supportsEffort bool
	}{
		{"anthropic", "claude-haiku-5-5", rates{"1/10", "1/2", "1/100", "1/8", "1/5"}, effort},
		{"anthropic", "claude-haiku-4-5", rates{"1", "5", "1/10", "5/4", "2"}, noEffort},
		{"anthropic", "claude-sonnet-5-5", rates{"2", "10", "1/10", "5/2", "4"}, effort},
		{"anthropic", "claude-sonnet-5-6", rates{"2", "10", "1/10", "5/2", "4"}, effort},
		{"anthropic", "claude-sonnet-5", rates{"2", "10", "1/5", "5/2", "4"}, effort},
		{"anthropic", "claude-sonnet-4-6", rates{"3", "15", "3/10", "15/4", "6"}, effort},
		{"anthropic", "claude-opus-5-5", rates{"4", "20", "1/5", "5", "8"}, effort},
		{"anthropic", "claude-opus-5-6", rates{"4", "20", "1/5", "5", "8"}, effort},
		{"anthropic", "claude-opus-5", rates{"5", "25", "1/2", "25/4", "10"}, effort},
		{"anthropic", "claude-opus-4-8", rates{"5", "25", "1/2", "25/4", "10"}, effort},
		{"anthropic", "claude-opus-4-7", rates{"5", "25", "1/2", "25/4", "10"}, effort},
		{"anthropic", "claude-opus-4-6", rates{"5", "25", "1/2", "25/4", "10"}, effort},
		{"anthropic", "claude-fable-5-2", rates{"8", "40", "1/5", "10", "16"}, effort},
		{"anthropic", "claude-fable-5-1", rates{"10", "50", "1/4", "25/2", "20"}, effort},
		{"anthropic", "claude-fable-5", rates{"10", "50", "1", "25/2", "20"}, effort},
		{"openai", "gpt-6.3-astra", rates{"8", "40", "2/5", "10", "10"}, effort},
		{"openai", "gpt-6.2-astra", rates{"8", "40", "2/5", "10", "10"}, effort},
		{"openai", "gpt-6-astra", rates{"10", "50", "1", "25/2", "25/2"}, effort},
		{"openai", "gpt-6.2-sol", rates{"2", "10", "1/10", "5/2", "5/2"}, effort},
		{"openai", "gpt-6.1-sol", rates{"2", "10", "1/10", "5/2", "5/2"}, effort},
		{"openai", "gpt-6-sol", rates{"2", "10", "1/5", "5/2", "5/2"}, effort},
		{"openai", "gpt-6.1-terra", rates{"1", "5", "1/20", "5/4", "5/4"}, effort},
		{"openai", "gpt-6-luna", rates{"1/10", "1/2", "1/100", "1/8", "1/8"}, effort},
		{"openai", "gpt-5.6-sol", rates{"5", "30", "1/2", "25/4", "25/4"}, effort},
		{"openai", "gpt-5.6-terra", rates{"2", "12", "1/5", "5/2", "5/2"}, effort},
		{"openai", "gpt-5.6-luna", rates{"1/5", "6/5", "1/50", "1/4", "1/4"}, effort},
		{"openai", "gpt-5.5", rates{"5", "30", "1/2", "5", "5"}, effort},
		{"openai", "gpt-5.4", rates{"5/2", "15", "1/4", "5/2", "5/2"}, effort},
		{"openai", "gpt-5.4-mini", rates{"3/4", "9/2", "3/40", "3/4", "3/4"}, effort},
		{"openai", "gpt-5.4-nano", rates{"1/5", "5/4", "1/50", "1/5", "1/5"}, effort},
		{"openai", "gpt-5.2", rates{"7/4", "14", "7/40", "7/4", "7/4"}, effort},
		{"openai", "gpt-5.1", rates{"5/4", "10", "1/8", "5/4", "5/4"}, effort},
	} {
		t.Run("should price "+tc.id, func(t *testing.T) {
			t.Parallel()

			spec, ok := aiprices.SpecFor(tc.service, tc.id, nil)

			checkSpec(t, tc.service, tc.id, spec, ok, tc.want, tc.supportsEffort)
		})
	}
}

func TestShouldFindDatedPrices(t *testing.T) {
	t.Parallel()
	const compact = "claude-haiku-4-5-20251101"
	const hyphenated = "gpt-5.5-2026-04-23"

	haiku, foundHaiku := aiprices.SpecFor("anthropic", compact, nil)
	gpt, foundGPT := aiprices.SpecFor("openai", hyphenated, nil)

	checkSpec(t, "anthropic", compact, haiku, foundHaiku, rates{"1", "5", "1/10", "5/4", "2"}, noEffort)
	checkSpec(t, "openai", hyphenated, gpt, foundGPT, rates{"5", "30", "1/2", "5", "5"}, effort)
}

func TestShouldRejectUnknownPrices(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, id string
		override    *config.Price
	}{
		{"openai", "gpt-5", nil},
		{"openai", "gpt-5-mini", nil},
		{"openai", "gpt-5-nano", nil},
		{"openai", "gpt-5.5-pro", nil},
		{"openai", "gpt-5.4-pro", nil},
		{"openai", "gpt-5.2-pro", nil},
		{"openai", "GPT-5.5", nil},
		{"openai", "gpt-5.5-2026-4-23", nil},
		{"openai", "gpt-5.5-2026-04-23x", nil},
		{"openai", "gpt-5.5-2026-04-23\n", nil},
		{"openai", "gpt-5.5-1234567", nil},
		{"openai", "gpt-5.5-123456789", nil},
		{"openai", "gpt-5.5-12345678-12345678", nil},
		{"openai", "gpt-5.5-12345678\n", nil},
		{"openrouter", "gpt-5.5", nil},
		{"OpenAI", "gpt-5.5", nil},
		{"anthropic", "claude-haiku-4-5-２０２５１１０１", nil},
		{"anthropic:claude-haiku", "4-5", nil},
		{"", "anthropic:claude-haiku-4-5", nil},
		{"other", "custom", amounts(4, 12)},
		{"openai", " gpt-5.5", nil},
		{"openai", "gpt-5.5 ", nil},
	} {
		t.Run("should reject "+tc.service+":"+tc.id, func(t *testing.T) {
			t.Parallel()

			spec, ok := aiprices.SpecFor(tc.service, tc.id, tc.override)

			if ok || spec != (aiprices.Spec{}) {
				t.Errorf("SpecFor(%q,%q) = %+v,%t, want empty,false", tc.service, tc.id, spec, ok)
			}
		})
	}
}

func TestShouldScaleCachePrices(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id       string
		override *config.Price
		want     rates
	}{
		{"claude-sonnet-5-6", amounts(4, 12), rates{"4", "12", "1/5", "5", "8"}},
		{"claude-sonnet-5-6", amounts(0, 0), rates{"0", "0", "0", "0", "0"}},
		{"claude-sonnet-4-6", amounts(1, 12), rates{"1", "12", "1/10", "5/4", "2"}},
	} {
		t.Run("should scale "+tc.id+" to "+tc.want[0], func(t *testing.T) {
			t.Parallel()

			spec, ok := aiprices.SpecFor("anthropic", tc.id, tc.override)

			checkSpec(t, "anthropic", tc.id, spec, ok, tc.want, effort)
		})
	}
}

func TestShouldDeriveUnknownCachePrices(t *testing.T) {
	t.Parallel()
	override := amounts(4, 12)

	spec, ok := aiprices.SpecFor("openrouter", "custom", override)

	checkSpec(t, "openrouter", "custom", spec, ok, rates{"4", "12", "2/5", "5", "8"}, noEffort)
}

func TestShouldKeepOllamaFree(t *testing.T) {
	t.Parallel()
	for name, override := range map[string]*config.Price{"should be free by default": nil, "should ignore override": amounts(4, 12)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			spec, ok := aiprices.SpecFor("ollama", "a", override)

			checkSpec(t, "ollama", "a", spec, ok, rates{"0", "0", "0", "0", "0"}, noEffort)
			prices := spec.Prices
			prices.Input.SetInt64(99)
			for _, other := range []*big.Rat{prices.Output, prices.CacheRead, prices.CacheWrite5m, prices.CacheWrite1h} {
				if other.Sign() != 0 {
					t.Errorf("changing input changed another Ollama rate to %v", other)
				}
			}
		})
	}
}

func TestShouldKeepPricesIndependent(t *testing.T) {
	t.Parallel()
	const id = "gpt-5.4-mini"
	listed := rates{"3/4", "9/2", "3/40", "3/4", "3/4"}
	override := amounts(4, 12)

	standard, found := aiprices.SpecFor("openai", id, nil)
	custom, overridden := aiprices.SpecFor("openai", id, override)

	checkSpec(t, "openai", id, standard, found, listed, effort)
	checkSpec(t, "openai", id, custom, overridden, rates{"4", "12", "2/5", "4", "4"}, effort)
	for _, prices := range []aiprices.Prices{standard.Prices, custom.Prices} {
		for _, amount := range []*big.Rat{prices.Input, prices.Output, prices.CacheRead, prices.CacheWrite5m, prices.CacheWrite1h} {
			amount.SetInt64(99)
		}
	}
	if override.InputPerMtok.RatString() != "4" || override.OutputPerMtok.RatString() != "12" {
		t.Errorf("changed override to %+v", override)
	}

	spec, ok := aiprices.SpecFor("openai", id, nil)

	checkSpec(t, "openai", id, spec, ok, listed, effort)
}
