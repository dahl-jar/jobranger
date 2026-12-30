package unicodetext

import (
	"strings"
	"unicode/utf8"
)

const (
	ellipsis            = "\u2026"
	trailingPunctuation = " ,;:-"
)

func Length(text string) int {
	return utf8.RuneCountInString(text)
}

func Head(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	for offset := range text {
		if limit == 0 {
			return text[:offset]
		}
		limit--
	}
	return text
}

func CutAtWord(text string, limit int) string {
	if Length(text) <= limit {
		return text
	}
	head := Head(text, max(limit, 1)-1)
	prefix := strings.TrimRight(beforeLastWord(head), trailingPunctuation)
	if prefix == "" {
		prefix = head
	}
	return prefix + ellipsis
}

func beforeLastWord(text string) string {
	trimmed := strings.TrimRightFunc(text, IsSpace)
	if separator := strings.LastIndexFunc(trimmed, IsSpace); separator >= 0 {
		prefix := strings.TrimRightFunc(trimmed[:separator], IsSpace)
		if prefix != "" {
			return prefix
		}
	}
	return TrimSpace(text)
}
