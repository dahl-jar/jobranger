package ads

import (
	"strings"
	"unicode"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const (
	fileSeparator = '\u001c'
	unitSeparator = '\u001f'
)

func DuplicateKey(company, title string) string {
	return keyPart(company) + ":" + keyPart(title)
}

func keyPart(text string) string {
	words := strings.FieldsFunc(unicodetext.Lower(text), wordSpace)
	for len(words) > 0 && companySuffix(words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	return strings.Join(words, " ")
}

func companySuffix(word string) bool {
	switch word {
	case "as", "asa", "sf", "ans":
		return true
	default:
		return false
	}
}

func wordSpace(letter rune) bool {
	return unicode.IsSpace(letter) || letter >= fileSeparator && letter <= unitSeparator
}
