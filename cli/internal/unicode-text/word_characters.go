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

var pictureSigns = unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x00A9, Hi: 0x00A9, Stride: 1},
		{Lo: 0x00AE, Hi: 0x00AE, Stride: 1},
		{Lo: 0x20E3, Hi: 0x20E3, Stride: 1},
		{Lo: 0x2117, Hi: 0x2117, Stride: 1},
		{Lo: 0x2120, Hi: 0x2122, Stride: 1},
		{Lo: 0x231A, Hi: 0x231B, Stride: 1},
		{Lo: 0x23E9, Hi: 0x23FA, Stride: 1},
		{Lo: 0x25FD, Hi: 0x25FE, Stride: 1},
		{Lo: 0x2600, Hi: 0x266C, Stride: 1},
		{Lo: 0x2670, Hi: 0x2767, Stride: 1},
		{Lo: 0x2795, Hi: 0x2797, Stride: 1},
		{Lo: 0x27B0, Hi: 0x27B0, Stride: 1},
		{Lo: 0x27BF, Hi: 0x27BF, Stride: 1},
		{Lo: 0x2B1B, Hi: 0x2B1C, Stride: 1},
		{Lo: 0x2B50, Hi: 0x2B55, Stride: 1},
		{Lo: 0xFE0F, Hi: 0xFE0F, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x1F000, Hi: 0x1F7FF, Stride: 1},
		{Lo: 0x1F900, Hi: 0x1FAFF, Stride: 1},
	},
}

func PictureLine(text string) int {
	line := 1
	for _, char := range text {
		if unicode.Is(&pictureSigns, char) {
			return line
		}
		if char == '\n' {
			line++
		}
	}
	return 0
}
