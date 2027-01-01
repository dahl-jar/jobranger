package pagetext

import (
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"
)

func ValidText(body []byte) string {
	if utf8.Valid(body) {
		return string(body)
	}
	return decodeWithReplacement(string(body))
}

func decodeWithReplacement(text string) string {
	decoded, _ := unicode.UTF8.NewDecoder().String(text)
	return decoded
}
