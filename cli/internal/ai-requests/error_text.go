package airequests

import (
	"strings"
	"unicode"
	"unicode/utf8"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const (
	fragmentLength = 12
	detailLimit    = 300
)

func Detail(body []byte, key string) string {
	if key == "" || strings.IndexFunc(key, func(character rune) bool { return character < '!' || character > '~' }) >= 0 {
		return ""
	}
	document, ok := jsonvalues.ReadDocument(body)
	if !ok {
		return ""
	}
	fields, ok := jsonvalues.ReadFields(document)
	if !ok {
		return ""
	}
	if _, exists := fields["error"]; exists {
		fields, ok = fields.Fields("error")
		if !ok {
			return ""
		}
	}
	message, ok := fields.Text("message")
	if !ok {
		return ""
	}
	return cleanDetail(message, key)
}

func keyFragments(key string) map[string]struct{} {
	lower := strings.ToLower(key)
	width := min(fragmentLength, len(key))
	fragments := make(map[string]struct{})
	for i := 0; i+width <= len(lower); i++ {
		fragments[lower[i:i+width]] = struct{}{}
	}
	return fragments
}

type fragmentScan struct {
	fragments map[string]struct{}
	window    []byte
}

func (scan *fragmentScan) matches(character rune) bool {
	if character > unicode.MaxASCII {
		scan.window = scan.window[:0]
		return false
	}
	if len(scan.window) == cap(scan.window) {
		scan.window = scan.window[:copy(scan.window, scan.window[1:])]
	}
	scan.window = utf8.AppendRune(scan.window, unicode.ToLower(character))
	_, found := scan.fragments[string(scan.window)]
	return found
}

func cleanDetail(message, key string) string {
	scan := fragmentScan{keyFragments(key), make([]byte, 0, min(fragmentLength, len(key)))}
	output := make([]rune, 0, detailLimit)
	space := false
	for _, character := range message {
		if unicode.IsSpace(character) {
			scan.window = scan.window[:0]
			space = len(output) > 0
			continue
		}
		if !unicode.IsPrint(character) {
			continue
		}
		if scan.matches(character) {
			return ""
		}
		if space && len(output) < detailLimit {
			output = append(output, ' ')
			space = false
		}
		if len(output) < detailLimit {
			output = append(output, character)
		}
	}
	return string(output)
}
