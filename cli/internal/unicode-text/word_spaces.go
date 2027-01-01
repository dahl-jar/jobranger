package unicodetext

import (
	"strings"
	"unicode"
)

const (
	fileSeparator = '\u001c'
	unitSeparator = '\u001f'
)

func IsSpace(char rune) bool {
	return unicode.IsSpace(char) || char >= fileSeparator && char <= unitSeparator
}

func TrimSpace(text string) string {
	return strings.TrimFunc(text, IsSpace)
}

func CollapseSpace(text string) string {
	return strings.Join(strings.FieldsFunc(text, IsSpace), " ")
}
