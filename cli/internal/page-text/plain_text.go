package pagetext

import (
	"html"
	"strings"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const tightMarks = ".,;:!?)"

type pageText struct {
	text   strings.Builder
	gap    bool
	inline bool
}

func PlainText(markup string) string {
	var page pageText
	start := 0
	for position := 0; position < len(markup); {
		if markup[position] != '<' {
			position++
			continue
		}
		length := strings.IndexByte(markup[position+1:], '>')
		if length < 0 {
			break
		}
		end := position + 1 + length
		if length == 0 {
			position = end + 1
			continue
		}
		page.writeText(markup[start:position])
		page.inline = (!page.gap || page.inline) && inlineTag(markup[position+1:end])
		page.gap = true
		position = end + 1
		start = position
	}
	page.writeText(markup[start:])
	return unicodetext.CollapseSpace(page.text.String())
}

func (page *pageText) writeText(text string) {
	if text == "" {
		return
	}
	decoded := html.UnescapeString(text)
	tight := strings.HasSuffix(page.text.String(), "(") || strings.IndexByte(tightMarks, decoded[0]) >= 0
	if page.gap && (!page.inline || !tight) {
		page.text.WriteByte(' ')
	}
	page.text.WriteString(decoded)
	page.gap = false
}

func inlineTag(tag string) bool {
	name := strings.TrimPrefix(tag, "/")
	if end := strings.IndexAny(name, " \t\n\f\r/"); end >= 0 {
		name = name[:end]
	}
	switch strings.ToLower(name) {
	case "b", "strong", "i", "em", "u", "a", "span":
		return true
	default:
		return false
	}
}
