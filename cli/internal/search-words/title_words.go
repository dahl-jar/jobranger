package searchwords

import (
	"strings"
	"unicode"
	"unicode/utf8"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const maxTitleLength = 1000

var nounEndings = [...]string{"", "e", "en", "ne", "er", "ene", "s"}

func (plan Plan) TitleMatches(title string) bool {
	if title == "" || utf8.RuneCountInString(title) > maxTitleLength {
		return false
	}
	if hasAcronym(title) {
		return true
	}
	lowered := strings.ToLower(title)
	return hasTerm(lowered, plan.selected) || hasCompound(lowered) ||
		hasTerm(lowered, words.GenericWords) && hasTerm(lowered, words.developer)
}

func hasAcronym(title string) bool {
	for position := range title {
		previous, _ := utf8.DecodeLastRuneInString(title[:position])
		if unicodetext.IsWord(previous) {
			continue
		}
		for _, acronym := range words.Acronyms {
			if rest, found := strings.CutPrefix(title[position:], acronym); found {
				next, _ := utf8.DecodeRuneInString(rest)
				if !unicodetext.IsWord(next) {
					return true
				}
			}
		}
	}
	return false
}

func hasTerm(title string, terms []string) bool {
	for position := range title {
		for _, term := range terms {
			if !strings.HasPrefix(title[position:], term) {
				continue
			}
			first, _ := utf8.DecodeRuneInString(term)
			previous, _ := utf8.DecodeLastRuneInString(title[:position])
			if !unicodetext.IsWord(previous) || !unicode.IsLetter(first) && !unicode.IsDigit(first) {
				return true
			}
		}
	}
	return false
}

func hasCompound(title string) bool {
	inWord, skip := false, false
	for position, character := range title {
		if !unicodetext.IsWord(character) {
			inWord = false
			continue
		}
		rest := title[position:]
		if !inWord {
			skip = excluded(rest)
			inWord = true
		}
		if !skip && startsNoun(rest) {
			return true
		}
	}
	return false
}

func excluded(start string) bool {
	for _, prefix := range words.NonSoftwarePrefixes {
		if rest, found := strings.CutPrefix(start, prefix); found && startsNoun(rest) {
			return true
		}
	}
	return false
}

func startsNoun(rest string) bool {
	for _, noun := range words.RoleNouns {
		if !strings.HasPrefix(rest, noun) {
			continue
		}
		for _, ending := range nounEndings {
			if tail, found := strings.CutPrefix(rest[len(noun):], ending); found {
				next, _ := utf8.DecodeRuneInString(tail)
				if !unicodetext.IsWord(next) {
					return true
				}
			}
		}
	}
	return false
}
