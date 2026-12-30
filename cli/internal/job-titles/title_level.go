package jobtitles

import (
	"regexp"
	"strings"

	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

var (
	juniorWords = regexp.MustCompile(`\b(?:junior|graduate|nyutdannet|trainee|intern|praktikant|sommerjobb)\b`)
	leadWords   = regexp.MustCompile(`\b(?:lead|principal|staff|architect|arkitekt|tech lead|teamleder)\b`)
	seniorWords = regexp.MustCompile(`\b(?:senior(?:utvikler|ingeniOr|rAdgiver)?|sr\.?|erfaren|experienced)\b`)
)

func titleLetter(char rune) rune {
	char = unicodetext.PatternLetter(char)
	switch char {
	case 'İ', 'ı':
		return 'i'
	case 'ſ':
		return 's'
	case '.', ' ', 'A', 'O', 'E':
		return char
	}
	switch {
	case char >= 'a' && char <= 'z':
		return char
	case unicodetext.IsWord(char):
		return '_'
	default:
		return '!'
	}
}

func Level(title string) (string, bool) {
	mapped := strings.Map(titleLetter, title)
	switch {
	case juniorWords.MatchString(mapped):
		return "", false
	case leadWords.MatchString(mapped):
		return jobroles.Lead, true
	case seniorWords.MatchString(mapped):
		return jobroles.Senior, true
	default:
		return "", false
	}
}
