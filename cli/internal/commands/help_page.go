package commands

import (
	"strings"

	displaytext "github.com/dahl-jar/jobranger/cli/internal/display-text"
)

const (
	indent    = "  "
	columnGap = "  "
	idToken   = "<id>"
)

type row struct{ name, description string }

func help(selected command, texts displaytext.Help) string {
	var page strings.Builder
	page.WriteString(texts.Description + "\n" + indent + texts.Descriptions[selected.path] + "\n")
	page.WriteString("\n" + texts.Usage + "\n" + indent + usage(selected, texts) + "\n")
	if selected.needsID {
		section(&page, texts.Arguments, []row{{idToken, texts.ID}})
	}
	options := []row{{"-?, -h, " + helpOption, texts.HelpOption}}
	if selected.path == "" {
		options = append(options, row{versionOption, texts.VersionOption})
	}
	section(&page, texts.Options, options)
	var children []row
	for _, child := range selected.children {
		name := selected.childName(child)
		children = append(children, row{name, texts.Descriptions[child.path]})
	}
	section(&page, texts.Commands, children)
	return page.String()
}

func usage(selected command, texts displaytext.Help) string {
	words := []string{program}
	if selected.path != "" {
		words = append(words, selected.path)
	}
	switch {
	case selected.needsID:
		words = append(words, idToken)
	case selected.path == "":
		words = append(words, "["+texts.Command+"]")
	case len(selected.children) > 0:
		words = append(words, "<"+texts.Command+">")
	}
	return strings.Join(append(words, "["+texts.Choices+"]"), " ")
}

func section(page *strings.Builder, heading string, rows []row) {
	if len(rows) == 0 {
		return
	}
	width := 0
	for _, entry := range rows {
		width = max(width, len(entry.name))
	}
	page.WriteString("\n" + heading + "\n")
	for _, entry := range rows {
		padding := strings.Repeat(" ", width-len(entry.name))
		page.WriteString(indent + entry.name + padding + columnGap + entry.description + "\n")
	}
}
