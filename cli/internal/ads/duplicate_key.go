package ads

import (
	"strings"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

func DuplicateKey(company, title string) string {
	return keyPart(company) + ":" + keyPart(title)
}

func keyPart(text string) string {
	words := strings.FieldsFunc(unicodetext.Lower(text), unicodetext.IsSpace)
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
