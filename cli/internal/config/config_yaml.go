package config

import (
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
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
	root, problems := parseDocument(text, fileName)
	if root == nil && len(problems) != 0 {
		return nil, problems
	}
	line := unicodetext.PictureLine(text)
	if line == 0 && root != nil {
		line = decodedPictureLine(root)
	}
	if line != 0 {
		return root, []Problem{{Location: fileName, Kind: PictureSign, Line: line}}
	}
	return root, problems
}

func decodedPictureLine(node *yaml.Node) int {
	if node.Kind == yaml.ScalarNode && unicodetext.PictureLine(node.Value) != 0 {
		return node.Line
	}
	for _, child := range node.Content {
		if line := decodedPictureLine(child); line != 0 {
			return line
		}
	}
	return 0
}

func parseDocument(text, fileName string) (*yaml.Node, []Problem) {
	invalid := func(line int) (*yaml.Node, []Problem) {
		return nil, []Problem{{Location: fileName, Kind: NotYAML, Line: line}}
	}
	if line := controlLine(text); line != 0 {
		return invalid(line)
	}
	source, breaks := maskedText(loaderText(text))
	loader, err := yaml.NewLoader(strings.NewReader(source))
	if err != nil {
		return nil, []Problem{loadProblem(err, fileName, source)}
	}
	var first, second yaml.Node
	if err := loader.Load(&first); errors.Is(err, io.EOF) {
		if line := restoreBreaks(nil, source, breaks); line != 0 {
			return invalid(line)
		}
		return nil, nil
	} else if err != nil {
		return nil, []Problem{loadProblem(err, fileName, source)}
	}
	root := first.Content[0]
	misplaced := restoreBreaks(root, source, breaks)
	var problems []Problem
	if fatal := walk(root, "", fileName, 0, &problems); fatal != nil {
		return nil, []Problem{*fatal}
	}
	if err := loader.Load(&second); errors.Is(err, io.EOF) {
		if misplaced != 0 {
			return invalid(misplaced)
		}
		return root, problems
	} else if err != nil {
		return nil, []Problem{loadProblem(err, fileName, source)}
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

var aliasName = regexp.MustCompile(`^\*[^\s,\[\]{}]`)

type aliasScan struct {
	line          []rune
	depth         int
	start, quoted bool
}

func aliasBeforeColon(line []rune) bool {
	scan := aliasScan{line: line, start: true}
	for i := 0; i < len(line); {
		if line[i] == '#' && (scan.start || i == 0 || scan.spaceAt(i-1)) {
			return false
		}
		if scan.start && line[i] == '*' {
			return aliasName.MatchString(string(line[i:]))
		}
		i = scan.advance(i)
	}
	return false
}

func (scan *aliasScan) spaceAt(i int) bool {
	return i < len(scan.line) && strings.ContainsRune(" \t", scan.line[i])
}

func (scan *aliasScan) advance(i int) int {
	if scan.spaceAt(i) {
		return i + 1
	}
	if scan.start {
		switch scan.line[i] {
		case '&', '!':
			return propertyEnd(scan.line, i)
		case '-', '?':
			if scan.spaceAt(i + 1) {
				return i + 1
			}
		case '"', '\'':
			scan.start, scan.quoted = false, true
			return quoteEnd(scan.line, i)
		case '[', '{':
			scan.depth++
			return i + 1
		}
	}
	scan.start = scan.separator(i)
	scan.quoted = false
	return i + 1
}

func (scan *aliasScan) separator(i int) bool {
	switch scan.line[i] {
	case ']', '}':
		if scan.depth > 0 {
			scan.depth--
		}
	case ',':
		return scan.depth > 0
	case ':':
		return scan.spaceAt(i+1) || scan.depth > 0 && scan.quoted
	}
	return false
}

func scannerAlias(source string, failure *yaml.LoadError) bool {
	const scanningAlias = "while scanning an alias"
	lineNumber := failure.Mark.Line
	for line := range strings.Lines(source) {
		if lineNumber > 1 {
			lineNumber--
			continue
		}
		chars := []rune(line)
		if failure.ContextMsg == scanningAlias {
			start := failure.ContextMark.Column - 1
			return start >= 0 && start < len(chars) && aliasName.MatchString(string(chars[start:]))
		}
		column := failure.Mark.Column
		return column > 0 && column <= len(chars) && chars[column-1] == ':' &&
			aliasBeforeColon(chars[:column])
	}
	return false
}

func loadProblem(err error, fileName, source string) Problem {
	problem := Problem{Location: fileName, Kind: NotYAML, Line: 1}
	failure, ok := errors.AsType[*yaml.LoadError](err)
	if !ok {
		return problem
	}
	if failure.Stage == yaml.ComposerStage && strings.HasPrefix(failure.Message, "unknown anchor '") ||
		failure.Stage == yaml.ScannerStage && scannerAlias(source, failure) {
		problem.Kind = AliasUsed
	}
	problem.Line = max(1, failure.Mark.Line)
	if failure.Stage == yaml.ScannerStage && failure.ContextMark.Line > 0 && failure.ContextMark.Line != failure.Mark.Line {
		problem.Line = failure.ContextMark.Line
	}
	return problem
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

func OpenFile(path string, known ...string) (*Section, error) {
	text, err := ReadText(path)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	root, problems := document(text, name)
	if len(problems) != 0 {
		return nil, &InvalidError{Problems: problems}
	}
	parent := section{problems: &problems}
	base := parent.open(root, name, known...)
	if base == nil {
		return nil, &InvalidError{Problems: problems}
	}
	values := make(map[string]*yaml.Node)
	indexValues(root, "", values)
	return &Section{base: base, values: values}, nil
}

func indexValues(node *yaml.Node, path string, values map[string]*yaml.Node) {
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			indexValues(node.Content[i+1], location(path, node.Content[i].Value), values)
		}
	case yaml.SequenceNode:
		for i, item := range node.Content {
			indexValues(item, location(path, strconv.Itoa(i)), values)
		}
	case yaml.ScalarNode:
		if values[path] == nil {
			values[path] = node
		}
	case yaml.AliasNode, yaml.DocumentNode, yaml.StreamNode:
		return
	}
}
