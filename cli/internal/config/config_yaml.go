package config

import (
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

const maxDepth = 32

func Language(path string) (string, bool) {
	text, err := ReadText(path)
	if err != nil {
		return "", false
	}
	root, _ := document(text, filepath.Base(path))
	if root == nil || root.Kind != yaml.MappingNode {
		return "", false
	}
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value != "language" {
			continue
		}
		value := root.Content[i+1]
		if value.Kind == yaml.ScalarNode && (value.Value == "en" || value.Value == "nb") {
			return value.Value, true
		}
		break
	}
	return "", false
}

var yamlVersion = regexp.MustCompile(`^%YAML +0*1\.0*[0-3] *(#.*)?$`)

func loaderText(text string) string {
	offset := 0
	for line := range strings.Lines(text) {
		content := strings.TrimSuffix(line, "\n")
		trimmed := strings.TrimLeft(content, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			offset += len(line)
			continue
		}
		if yamlVersion.MatchString(content) {
			return text[:offset] + "%YAML 1.1" + text[offset+len(content):]
		}
		break
	}
	return text
}

func document(text, fileName string) (*yaml.Node, []Problem) {
	invalid := func(line int) (*yaml.Node, []Problem) {
		return nil, []Problem{{Location: fileName, Kind: NotYAML, Line: line}}
	}
	if line := controlLine(text); line != 0 {
		return invalid(line)
	}
	loader, err := yaml.NewLoader(strings.NewReader(loaderText(text)))
	if err != nil {
		return invalid(errorLine(err))
	}
	var first, second yaml.Node
	if err := loader.Load(&first); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return invalid(errorLine(err))
	}
	root := first.Content[0]
	var problems []Problem
	if fatal := walk(root, "", fileName, 0, &problems); fatal != nil {
		return nil, []Problem{*fatal}
	}
	if err := loader.Load(&second); errors.Is(err, io.EOF) {
		return root, problems
	} else if err != nil {
		return invalid(errorLine(err))
	}
	return invalid(second.Line)
}

func controlLine(text string) int {
	line := 1
	for _, char := range text {
		switch {
		case char == '\n':
			line++
		case char == '\t' || char == 0x85, char >= 0x20 && char <= 0x7e, char >= 0xa0 && char <= 0xfffd, char >= 0x10000:
		default:
			return line
		}
	}
	return 0
}

func errorLine(err error) int {
	failure, ok := errors.AsType[*yaml.LoadError](err)
	if !ok {
		return 1
	}
	if failure.Stage == yaml.ScannerStage && failure.ContextMark.Line > 0 && failure.ContextMark.Line != failure.Mark.Line {
		return failure.ContextMark.Line
	}
	return max(1, failure.Mark.Line)
}

func location(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func walk(node *yaml.Node, path, fileName string, depth int, problems *[]Problem) *Problem {
	if depth > maxDepth {
		return &Problem{Location: fileName, Kind: NotYAML, Line: node.Line}
	}
	switch node.Kind {
	case yaml.DocumentNode, yaml.StreamNode, yaml.ScalarNode:
		return nil
	case yaml.AliasNode:
		return &Problem{Location: path, Kind: AliasUsed}
	case yaml.SequenceNode:
		for i, item := range node.Content {
			if fatal := walk(item, location(path, strconv.Itoa(i)), fileName, depth+1, problems); fatal != nil {
				return fatal
			}
		}
	case yaml.MappingNode:
		return walkMapping(node, path, fileName, depth, problems)
	}
	return nil
}

func walkMapping(node *yaml.Node, path, fileName string, depth int, problems *[]Problem) *Problem {
	seen := make(map[string]bool)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Kind != yaml.ScalarNode {
			return &Problem{Location: fileName, Kind: NotYAML, Line: key.Line}
		}
		field := location(path, key.Value)
		if fatal := walk(node.Content[i+1], field, fileName, depth+1, problems); fatal != nil {
			return fatal
		}
		if seen[key.Value] {
			*problems = append(*problems, Problem{Location: field, Kind: DuplicateKey})
		}
		seen[key.Value] = true
	}
	return nil
}
