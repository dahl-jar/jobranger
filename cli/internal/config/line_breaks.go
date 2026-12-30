package config

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

const (
	separators = "\u0085\u2028\u2029"
	masks      = "\u0080\u0081\u0082"
)

type lineBreak struct {
	offset, line int
	trailing     bool
}

func maskedText(text string) (string, []lineBreak) {
	if !strings.ContainsAny(text, separators) {
		return text, nil
	}
	source := []rune(text)
	line := strings.Count(text, "\n") + 1
	trailing := true
	var breaks []lineBreak
	for i := len(source) - 1; i >= 0; i-- {
		switch source[i] {
		case '\n':
			line--
			trailing = true
		case '#':
			trailing = true
		case ' ':
		case '\u0085', '\u2028', '\u2029':
			breaks = append(breaks, lineBreak{offset: i, line: line, trailing: trailing})
			if trailing {
				source[i] = ' '
			} else {
				source[i] = []rune(masks)[slices.Index([]rune(separators), source[i])]
			}
		default:
			trailing = false
		}
	}
	slices.Reverse(breaks)
	return string(source), breaks
}

type breakCursor struct {
	source     []rune
	lines      []int
	remaining  []lineBreak
	firstError int
	marker     rune
}

func restoreBreaks(root *yaml.Node, source string, breaks []lineBreak, marker rune) int {
	if len(breaks) == 0 {
		return 0
	}
	cursor := breakCursor{source: []rune(source), lines: []int{0}, remaining: breaks, marker: marker}
	for i, char := range cursor.source {
		if char == '\n' {
			cursor.lines = append(cursor.lines, i+1)
		}
	}
	stack := []*yaml.Node{root}
	for len(stack) > 0 && len(cursor.remaining) > 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node == nil || node.Kind == yaml.AliasNode {
			continue
		}
		if node.Kind == yaml.ScalarNode {
			cursor.restore(node)
			continue
		}
		for _, child := range slices.Backward(node.Content) {
			stack = append(stack, child)
		}
	}
	cursor.outside(len(cursor.source))
	return cursor.firstError
}

func (cursor *breakCursor) outside(end int) {
	for len(cursor.remaining) > 0 && cursor.remaining[0].offset < end {
		item := cursor.remaining[0]
		if !item.trailing && cursor.firstError == 0 {
			cursor.firstError = item.line
		}
		cursor.remaining = cursor.remaining[1:]
	}
}

func (cursor *breakCursor) restore(node *yaml.Node) {
	start := cursor.lines[node.Line-1] + node.Column - 1
	cursor.outside(start)
	end := scalarEnd(cursor.source, start, node)
	if len(cursor.remaining) == 0 || cursor.remaining[0].offset >= end {
		return
	}
	span := breakSpan(cursor.source, start, end, node, cursor.marker)
	for len(cursor.remaining) > 0 && cursor.remaining[0].offset < end {
		item := cursor.remaining[0]
		if !span.allowedBreak(cursor.source, item) && cursor.firstError == 0 {
			cursor.firstError = item.line
		}
		cursor.remaining = cursor.remaining[1:]
	}
	node.Value = foldBreaks(node.Value, span.plain)
}

func tokenStart(source []rune, start int) int {
	for start < len(source) && (source[start] == '&' || source[start] == '!') {
		start = propertyEnd(source, start)
		for start < len(source) {
			if source[start] == '#' {
				start = lineEnd(source, start)
			} else if strings.ContainsRune(" \n\t", source[start]) {
				start++
			} else {
				break
			}
		}
	}
	return start
}

func propertyEnd(source []rune, start int) int {
	if source[start] == '!' && start+1 < len(source) && source[start+1] == '<' {
		if offset := slices.Index(source[start:], '>'); offset >= 0 {
			return start + offset + 1
		}
		return len(source)
	}
	for start < len(source) && !strings.ContainsRune(" \n\t,[]{}", source[start]) {
		start++
	}
	return start
}

func scalarEnd(source []rune, start int, node *yaml.Node) int {
	token := tokenStart(source, start)
	if node.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		return quoteEnd(source, token)
	}
	block := node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
	if block {
		token = lineEnd(source, token)
	}
	end := contentEnd(source, token, node.Value)
	if !block {
		return end
	}
	if end > token {
		end = lineEnd(source, end)
	}
	for end < len(source) {
		next := lineEnd(source, end)
		if strings.Trim(string(source[end:next]), " \n"+masks) != "" {
			break
		}
		if source[next-1] != '\n' && strings.Trim(node.Value, "\n") == "" {
			feeds := strings.Count(string(source[token:end]), "\n")
			node.Value = node.Value[:min(feeds, len(node.Value))]
			break
		}
		end = next
	}
	return end
}

func lineEnd(source []rune, start int) int {
	if offset := slices.Index(source[start:], '\n'); offset >= 0 {
		return start + offset + 1
	}
	return len(source)
}

func quoteEnd(source []rune, start int) int {
	for i := start + 1; i < len(source); i++ {
		if source[start] == '"' && source[i] == '\\' {
			i++
			continue
		}
		if source[i] != source[start] {
			continue
		}
		if source[i] == '\'' && i+1 < len(source) && source[i+1] == '\'' {
			i++
			continue
		}
		return i + 1
	}
	return len(source)
}

type scalarSpan struct {
	plain, blocked bool
	first          int
}

func hasMarker(text []rune, marker rune) bool {
	for i, char := range text {
		if char == marker && i+1 < len(text) && markerDigit(text[i+1]) {
			return true
		}
	}
	return false
}

func breakSpan(source []rune, start, end int, node *yaml.Node, marker rune) scalarSpan {
	text := source[start:end]
	span := scalarSpan{
		plain: node.Style&^yaml.TaggedStyle == 0,
		blocked: node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 || slices.Contains(text, '\n') ||
			node.Style&yaml.DoubleQuotedStyle != 0 && (slices.Contains(text, '\\') || hasMarker(text, marker)),
		first: start,
	}
	for span.first < end && strings.ContainsRune(masks, source[span.first]) {
		span.first++
	}
	return span
}

func (span scalarSpan) allowedBreak(source []rune, item lineBreak) bool {
	if item.trailing || span.blocked {
		return false
	}
	if span.plain && (item.offset <= span.first || source[item.offset-1] == ':') {
		return false
	}
	const markerWidth = 3
	next := item.offset + 1
	marker := string(source[next:min(next+markerWidth, len(source))])
	return marker != "---" && marker != "..."
}

var breakRun = regexp.MustCompile(`[ \t]*[\x{80}-\x{82}][ \t\x{80}-\x{82}]*`)

func foldBreaks(value string, plain bool) string {
	var result strings.Builder
	from := 0
	for _, run := range breakRun.FindAllStringIndex(value, -1) {
		result.WriteString(value[from:run[0]])
		from = run[1]
		if plain && from == len(value) {
			break
		}
		result.WriteString(foldRun(value[run[0]:from]))
	}
	result.WriteString(value[from:])
	return result.String()
}

func foldRun(run string) string {
	var result strings.Builder
	count := 0
	for _, char := range run {
		switch char {
		case ' ', '\t':
			continue
		case '\u0080':
			if count > 0 {
				result.WriteByte('\n')
			}
		default:
			result.WriteRune([]rune(separators)[char-'\u0080'])
		}
		count++
	}
	if count == 1 && result.Len() == 0 {
		return " "
	}
	return result.String()
}

func contentEnd(source []rune, token int, value string) int {
	end := token
	for _, char := range value {
		if strings.ContainsRune(" \t\n", char) {
			continue
		}
		for end < len(source) && strings.ContainsRune(" \t\n", source[end]) {
			end++
		}
		if end == len(source) || source[end] != char {
			break
		}
		end++
	}
	return end
}
