package unicodetext

import "unicode"

func IsWord(char rune) bool {
	return char == '_' || unicode.IsLetter(char) || unicode.IsNumber(char)
}

func PatternLetter(char rune) rune {
	switch char {
	case 'K':
		return 'k'
	case 'å', 'Å', 'Å':
		return 'A'
	case 'ø', 'Ø':
		return 'O'
	case 'æ', 'Æ':
		return 'E'
	}
	if char >= 'A' && char <= 'Z' {
		return char + 'a' - 'A'
	}
	return char
}
