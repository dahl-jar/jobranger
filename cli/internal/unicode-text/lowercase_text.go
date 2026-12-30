package unicodetext

import (
	"strings"
	"unicode"
)

const (
	dottedI      = '\u0130'
	smallDottedI = "i\u0307"
	capitalSigma = 'Σ'
	finalSigma   = 'ς'
	smallSigma   = 'σ'
	midLetters   = "'.:\u00b7\u0387\u055f\u05f4\u2018\u2019\u2024\u2027\ufe13\ufe52\ufe55\uff07\uff0e\uff1a"
)

func Lower(text string) string {
	letters := []rune(text)
	var lower strings.Builder
	lower.Grow(len(text))
	for index, letter := range letters {
		switch letter {
		case dottedI:
			lower.WriteString(smallDottedI)
		case capitalSigma:
			if casedNeighbor(letters, index, -1) && !casedNeighbor(letters, index, 1) {
				lower.WriteRune(finalSigma)
			} else {
				lower.WriteRune(smallSigma)
			}
		default:
			lower.WriteRune(unicode.ToLower(letter))
		}
	}
	return lower.String()
}

func casedNeighbor(letters []rune, index, step int) bool {
	for i := index + step; i >= 0 && i < len(letters); i += step {
		if !ignored(letters[i]) {
			return cased(letters[i])
		}
	}
	return false
}

func ignored(letter rune) bool {
	return strings.ContainsRune(midLetters, letter) || unicode.In(letter, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

func cased(letter rune) bool {
	return unicode.IsUpper(letter) || unicode.IsLower(letter) || unicode.IsTitle(letter) ||
		unicode.In(letter, unicode.Other_Lowercase, unicode.Other_Uppercase)
}
