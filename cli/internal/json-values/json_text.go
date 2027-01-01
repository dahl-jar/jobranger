package jsonvalues

import (
	"encoding/json/jsontext"
	"math"
	"strconv"
)

const (
	smallestFixed   = 1e-4
	firstScientific = 1e16
	wholeFraction   = ".0"
)

func AppendString(target []byte, text string) []byte {
	quoted, _ := jsontext.AppendQuote(target, text)
	return quoted
}

func AppendStrings(target []byte, items []string, separator string) []byte {
	target = append(target, '[')
	for i, item := range items {
		if i > 0 {
			target = append(target, separator...)
		}
		target = AppendString(target, item)
	}
	return append(target, ']')
}

func AppendNumber(target []byte, number float64) []byte {
	magnitude := math.Abs(number)
	if magnitude != 0 && (magnitude < smallestFixed || magnitude >= firstScientific) {
		return strconv.AppendFloat(target, number, 'e', -1, 64)
	}
	target = strconv.AppendFloat(target, number, 'f', -1, 64)
	if math.Trunc(number) == number {
		target = append(target, wholeFraction...)
	}
	return target
}
