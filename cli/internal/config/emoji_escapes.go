package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"go.yaml.in/yaml/v4"
)

const (
	escapeWidth   = 6
	pairWidth     = 2 * escapeWidth
	markerDigits  = pairWidth - 1
	markerLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

var escapePair = regexp.MustCompile(`\\\\|\\u[dD][89aAbB][[:xdigit:]]{2}\\u[dD][c-fC-F][[:xdigit:]]{2}`)

type escapeMarkers struct {
	letter rune
	pairs  map[string]string
}

func markerDigit(char rune) bool {
	return char >= '0' && char <= '9'
}

func unusedLetter(source string) rune {
	const firstFallback = '\u4E00'
	const lastFallback = '\u9FFF'
	used := make(map[rune]bool)
	var previous rune
	for i, char := range source {
		if char == '\\' || markerDigit(char) {
			used[previous] = true
		}
		if char == '\\' {
			used[escapedLetter(source[i:])] = true
		}
		previous = char
	}
	for _, letter := range markerLetters {
		if !used[letter] {
			return letter
		}
	}
	for letter := firstFallback; letter <= lastFallback; letter++ {
		if !used[letter] {
			return letter
		}
	}
	return 0
}

func escapedLetter(text string) rune {
	const shortWidth = 4
	const longWidth = 10
	var width int
	switch {
	case strings.HasPrefix(text, `\x`):
		width = shortWidth
	case strings.HasPrefix(text, `\u`):
		width = escapeWidth
	case strings.HasPrefix(text, `\U`):
		width = longWidth
	default:
		return 0
	}
	if len(text) < width {
		return 0
	}
	value, err := strconv.ParseUint(text[2:width], 16, 16)
	if err != nil {
		return 0
	}
	return rune(value)
}

func combineEscapes(source string) (string, escapeMarkers) {
	var markers escapeMarkers
	if !strings.Contains(source, `\u`) {
		return source, markers
	}
	markers.letter = unusedLetter(source)
	if markers.letter == 0 {
		return source, markers
	}
	markers.pairs = make(map[string]string)
	text := escapePair.ReplaceAllStringFunc(source, func(pair string) string {
		if len(pair) != pairWidth {
			return pair
		}
		marker := fmt.Sprintf("%c%0*d", markers.letter, markerDigits, len(markers.pairs))
		markers.pairs[marker] = pair
		return marker
	})
	return text, markers
}

func (markers escapeMarkers) restore(root *yaml.Node) {
	if len(markers.pairs) == 0 {
		return
	}
	pattern := regexp.MustCompile(fmt.Sprintf(`%c[0-9]{%d}`, markers.letter, markerDigits))
	stack := []*yaml.Node{root}
	for len(stack) > 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = append(stack[:last], node.Content...)
		if node.Kind != yaml.ScalarNode {
			continue
		}
		node.Value = pattern.ReplaceAllStringFunc(node.Value, func(marker string) string {
			pair := markers.pairs[marker]
			if node.Style&yaml.DoubleQuotedStyle == 0 {
				return pair
			}
			return string(utf16.DecodeRune(escapedLetter(pair), escapedLetter(pair[escapeWidth:])))
		})
	}
}
