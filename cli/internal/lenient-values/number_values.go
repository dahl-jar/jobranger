package lenientvalues

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var numberForm = regexp.MustCompile(`\A[+-]?(?:[iI][nN][fF](?:[iI][nN][iI][tT][yY])?|[nN][aA][nN]|(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)\z`)

func Number(text string) (float64, bool) {
	if number, ok := parseNumber(strings.TrimSpace(text)); ok {
		return number, true
	}
	if !strings.Contains(text, "_") || strings.HasPrefix(text, "_") ||
		strings.HasSuffix(text, "_") || strings.Contains(text, "__") {
		return 0, false
	}
	return parseNumber(strings.ReplaceAll(text, "_", ""))
}

func parseNumber(text string) (float64, bool) {
	if !numberForm.MatchString(text) {
		return 0, false
	}
	if strings.EqualFold(strings.TrimLeft(text, "+-"), "nan") {
		return math.NaN(), true
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return number, true
}
