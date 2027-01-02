package config

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

const (
	MicrosPerUSD     = 1_000_000
	TokensPerMillion = 1_000_000
	maxScale         = 28
	coefficientBits  = 96
	maxDigits        = 29
	asciiSpace       = " \t\r\n\v\f"
)

var decimal = regexp.MustCompile(`^([+-]?)([0-9]*)(?:\.([0-9]*))?(?:[eE]([+-]?[0-9]+))?$`)

func (parent section) amount(key string) *big.Rat {
	text := parent.text(key)
	if text == nil {
		return nil
	}
	value, ok := ParseAmount(*text)
	if !ok {
		parent.fail(key, NotNumber)
	}
	return value
}

func (parent section) requiredAmount(key string) *big.Rat {
	if missing(parent.fields[key]) {
		parent.fail(key, Required)
		return nil
	}
	return parent.amount(key)
}

func MicroUSD(usd *big.Rat) *big.Int {
	scaled := new(big.Int).Mul(usd.Num(), big.NewInt(MicrosPerUSD))
	whole, remainder := new(big.Int).DivMod(scaled, usd.Denom(), new(big.Int))
	comparison := remainder.Lsh(remainder, 1).Cmp(usd.Denom())
	if comparison > 0 || comparison == 0 && whole.Bit(0) == 1 {
		whole.Add(whole, big.NewInt(1))
	}
	return whole
}

func ParseAmount(text string) (*big.Rat, bool) {
	parts := decimal.FindStringSubmatch(strings.Trim(text, asciiSpace))
	if parts == nil || parts[2] == "" && parts[3] == "" {
		return nil, false
	}
	digits := strings.TrimLeft(parts[2]+parts[3], "0")
	if digits == "" {
		return new(big.Rat), true
	}
	exponent := 0
	if parts[4] != "" {
		parsed, err := strconv.Atoi(parts[4])
		if err != nil {
			if strings.HasPrefix(parts[4], "-") {
				return new(big.Rat), true
			}
			return nil, false
		}
		exponent = parsed
	}
	if exponent > len(parts[3])+maxDigits {
		return nil, false
	}
	if exponent < -len(digits)-maxScale {
		return new(big.Rat), true
	}
	point := len(digits) - len(parts[3]) + exponent
	return decimalAmount(digits, point, parts[1] == "-")
}

func decimalAmount(digits string, point int, negative bool) (*big.Rat, bool) {
	if point > maxDigits {
		return nil, false
	}
	for scale := min(maxScale, maxDigits-point); scale >= 0; scale-- {
		coefficient := rounded(digits, point+scale)
		if coefficient.BitLen() > coefficientBits {
			continue
		}
		if negative {
			coefficient.Neg(coefficient)
		}
		denominator := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
		return new(big.Rat).SetFrac(coefficient, denominator), true
	}
	return nil, false
}

func rounded(digits string, keep int) *big.Int {
	if keep < 0 {
		return new(big.Int)
	}
	if keep >= len(digits) {
		digits += strings.Repeat("0", keep-len(digits))
	}
	coefficient := new(big.Int)
	if keep > 0 {
		coefficient.SetString(digits[:keep], 10)
	}
	if keep == len(digits) {
		return coefficient
	}
	tail := digits[keep:]
	if tail[0] > '5' || tail[0] == '5' && (coefficient.Bit(0) == 1 || strings.Trim(tail[1:], "0") != "") {
		coefficient.Add(coefficient, big.NewInt(1))
	}
	return coefficient
}
