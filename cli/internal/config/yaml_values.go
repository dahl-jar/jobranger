package config

import (
	"math"
	"math/big"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"

	lenientvalues "github.com/dahl-jar/jobranger/cli/internal/lenient-values"
)

type valueKind uint8

const (
	otherValue valueKind = iota
	nullValue
	textValue
	numberValue
)

type yamlValue struct {
	kind   valueKind
	text   string
	number float64
}

var (
	floatPattern     = regexp.MustCompile(`^(?:[-+]?[0-9][0-9_]*\.[0-9_]*(?:[eE][-+]?[0-9]+)?|[-+]?[0-9][0-9_]*[eE][-+]?[0-9]+|[-+]?\.[0-9_]+(?:[eE][-+][0-9]+)?|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))\z`)
	integerPattern   = regexp.MustCompile(`^(?:[-+]?0b[0-1_]+|[-+]?0o?[0-7_]+|[-+]?[0-9_]+|[-+]?0x[0-9a-fA-F_]+)\z`)
	timestampPattern = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)\z`)
)

func scalarValue(node *yaml.Node) yamlValue {
	if node == nil || node.Kind != yaml.ScalarNode {
		return yamlValue{kind: otherValue}
	}
	if node.Style&yaml.TaggedStyle != 0 && node.Tag != "!" {
		return explicitValue(node.Tag, node.Value)
	}
	if node.Style&^yaml.TaggedStyle != 0 {
		return yamlValue{kind: textValue, text: node.Value}
	}
	return plainValue(node.Value)
}

func plainValue(text string) yamlValue {
	if plainNull(text) {
		return yamlValue{kind: nullValue}
	}
	switch text {
	case "true", "True", "TRUE":
		return yamlValue{kind: numberValue, number: 1}
	case "false", "False", "FALSE":
		return yamlValue{kind: numberValue}
	case "<<", "=":
		return yamlValue{kind: otherValue}
	}
	if strings.Trim(text, "0123456789") == "" {
		return integerValue(text)
	}
	if floatPattern.MatchString(text) {
		return floatValue(text)
	}
	if strings.IndexByte("+-0123456789", text[0]) >= 0 && integerPattern.MatchString(text) {
		return integerValue(text)
	}
	if timestampPattern.MatchString(text) {
		return yamlValue{kind: otherValue}
	}
	return yamlValue{kind: textValue, text: text}
}

func explicitValue(tag, text string) yamlValue {
	switch tag {
	case "!!int":
		return integerValue(text)
	case "!!float":
		return floatValue(text)
	case "!!null":
		return yamlValue{kind: nullValue}
	case "!!bool":
		switch strings.ToLower(text) {
		case "yes", "y", "true", "on":
			return yamlValue{kind: numberValue, number: 1}
		case "no", "n", "false", "off":
			return yamlValue{kind: numberValue}
		}
	}
	return yamlValue{kind: otherValue}
}

func signedDigits(text string) (digits string, negative bool) {
	digits = strings.ReplaceAll(text, "_", "")
	if digits != "" && (digits[0] == '-' || digits[0] == '+') {
		return digits[1:], digits[0] == '-'
	}
	return digits, false
}

func integerValue(text string) yamlValue {
	digits, negative := signedDigits(text)
	digits, radix := integerBase(digits)
	if digits == "" || digits[0] == '+' || digits[0] == '-' {
		return yamlValue{kind: otherValue}
	}
	const maxBinaryDigits = 1024
	if len(strings.TrimLeft(digits, "0")) > maxBinaryDigits {
		return yamlValue{kind: otherValue}
	}
	magnitude, ok := new(big.Int).SetString(digits, radix)
	if !ok {
		return yamlValue{kind: otherValue}
	}
	number, _ := magnitude.Float64()
	if math.IsInf(number, 0) {
		return yamlValue{kind: otherValue}
	}
	if negative && number != 0 {
		number = -number
	}
	return yamlValue{kind: numberValue, number: number}
}

func floatValue(text string) yamlValue {
	digits, negative := signedDigits(text)
	if strings.TrimSpace(digits) != digits {
		return yamlValue{kind: otherValue}
	}
	digits = strings.ToLower(digits)
	var number float64
	switch digits {
	case ".inf":
		number = math.Inf(1)
	case ".nan":
		number = math.NaN()
	default:
		var ok bool
		number, ok = lenientvalues.Number(digits)
		if !ok {
			return yamlValue{kind: otherValue}
		}
	}
	if negative {
		number = -number
	}
	return yamlValue{kind: numberValue, number: number}
}

func integerBase(digits string) (string, int) {
	radix := 10
	switch {
	case strings.HasPrefix(digits, "0b"):
		digits, radix = digits[2:], 2
	case strings.HasPrefix(digits, "0o"):
		digits, radix = digits[2:], 8
	case strings.HasPrefix(digits, "0x"):
		digits, radix = digits[2:], 16
	}
	return digits, radix
}
