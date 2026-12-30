package config

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"go.yaml.in/yaml/v4"
)

const (
	escapeWidth  = 6
	pairWidth    = 2 * escapeWidth
	paddingWidth = 2
	pairPadding  = "\u0083\u0083"
)

var escapePair = regexp.MustCompile(`\\\\|\\u[dD][89aAbB][[:xdigit:]]{2}\\u[dD][c-fC-F][[:xdigit:]]{2}`)

func combineEscapes(source string) string {
	if !strings.Contains(source, `\u`) {
		return source
	}
	return escapePair.ReplaceAllStringFunc(source, func(pair string) string {
		if len(pair) != pairWidth {
			return pair
		}
		high, highErr := strconv.ParseUint(pair[2:escapeWidth], 16, 16)
		low, lowErr := strconv.ParseUint(pair[escapeWidth+2:], 16, 16)
		if highErr != nil || lowErr != nil {
			return pair
		}
		return fmt.Sprintf(`\U%08X`, utf16.DecodeRune(rune(high), rune(low))) + pairPadding
	})
}

func restoreEscapes(root *yaml.Node, original, source string) {
	if !strings.Contains(source, pairPadding) {
		return
	}
	before, after := []rune(original), []rune(source)
	lines := []int{0}
	for i, char := range after {
		if char == '\n' {
			lines = append(lines, i+1)
		}
	}
	stack := []*yaml.Node{root}
	for len(stack) > 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = append(stack[:last], node.Content...)
		if node.Kind != yaml.ScalarNode || !strings.Contains(node.Value, pairPadding) {
			continue
		}
		start := lines[node.Line-1] + node.Column - 1
		if node.Style&yaml.DoubleQuotedStyle != 0 {
			end := quoteEnd(after, tokenStart(after, start))
			count := strings.Count(string(after[start:end]), pairPadding)
			node.Value = strings.Replace(node.Value, pairPadding, "", count)
			continue
		}
		if node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			start = lineEnd(after, tokenStart(after, start))
		}
		node.Value = literalPairs(node.Value, before[start:], after[start:])
	}
}

func literalPairs(value string, before, after []rune) string {
	const encodedWidth = pairWidth - paddingWidth
	var result strings.Builder
	for {
		index := strings.Index(value, pairPadding)
		if index < 0 {
			result.WriteString(value)
			return result.String()
		}
		offset := slices.Index(after, '\u0083')
		result.WriteString(value[:index-encodedWidth])
		result.WriteString(string(before[offset-encodedWidth : offset+paddingWidth]))
		before, after = before[offset+paddingWidth:], after[offset+paddingWidth:]
		value = value[index+len(pairPadding):]
	}
}
