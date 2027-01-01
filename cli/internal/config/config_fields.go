package config

import (
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

type section struct {
	path     string
	fields   map[string]*yaml.Node
	problems *[]Problem
}

func (parent section) fail(key string, kind Kind, allowed ...string) {
	*parent.problems = append(*parent.problems, Problem{Location: location(parent.path, key), Kind: kind, Allowed: allowed})
}

func (parent section) open(node *yaml.Node, path string, known ...string) *section {
	if node == nil || node.Kind != yaml.MappingNode {
		*parent.problems = append(*parent.problems, Problem{Location: path, Kind: NotSection})
		return nil
	}
	if parent.fields == nil {
		path = ""
	}
	child := &section{path: path, fields: make(map[string]*yaml.Node), problems: parent.problems}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if !slices.Contains(known, key) {
			child.fail(key, UnknownKey)
		}
		child.fields[key] = node.Content[i+1]
	}
	return child
}

func missing(node *yaml.Node) bool {
	if node == nil {
		return true
	}
	if node.Kind != yaml.ScalarNode || node.Style&^yaml.TaggedStyle != 0 {
		return false
	}
	return plainNull(node.Value)
}

func plainNull(text string) bool {
	switch text {
	case "", "~", "null", "Null", "NULL":
		return true
	}
	return false
}

func (parent section) child(key string, known ...string) *section {
	node := parent.fields[key]
	if missing(node) {
		return nil
	}
	return parent.open(node, location(parent.path, key), known...)
}

func (parent section) requiredChild(key string, known ...string) *section {
	if missing(parent.fields[key]) {
		parent.fail(key, Required)
		return nil
	}
	return parent.child(key, known...)
}

func (parent section) text(key string) *string {
	node := parent.fields[key]
	if missing(node) {
		return nil
	}
	if node.Kind != yaml.ScalarNode {
		parent.fail(key, NotText)
		return nil
	}
	return new(node.Value)
}

func (parent section) requiredValue(key string) *string {
	if missing(parent.fields[key]) {
		parent.fail(key, Required)
		return nil
	}
	return parent.text(key)
}

func (parent section) required(key string) string {
	value := parent.requiredValue(key)
	if value == nil {
		return ""
	}
	if strings.TrimSpace(*value) == "" {
		parent.fail(key, Required)
		return ""
	}
	return *value
}

func (parent section) boolean(key string) (bool, bool) {
	value := parent.text(key)
	if value == nil {
		return false, false
	}
	switch strings.ToLower(*value) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	parent.fail(key, NotBoolean)
	return false, false
}

func (parent section) flag(key string) bool {
	value, _ := parent.boolean(key)
	return value
}

func (parent section) flagOrTrue(key string) bool {
	value, ok := parent.boolean(key)
	return !ok || value
}

func (parent section) choice(key string, allowed ...string) string {
	value := parent.text(key)
	if value == nil {
		return ""
	}
	if !slices.Contains(allowed, *value) {
		parent.fail(key, NotChoice, allowed...)
		return ""
	}
	return *value
}

func (parent section) list(key string) []*yaml.Node {
	node := parent.fields[key]
	if node == nil {
		return nil
	}
	if node.Kind != yaml.SequenceNode {
		parent.fail(key, NotList)
		return nil
	}
	if node.Content == nil {
		return []*yaml.Node{}
	}
	return node.Content
}

func (parent section) texts(key string, allowed ...string) []string {
	nodes := parent.list(key)
	if nodes == nil {
		return nil
	}
	values := make([]string, 0, len(nodes))
	var positions []int
	for i, node := range nodes {
		if node.Kind != yaml.ScalarNode || missing(node) {
			parent.fail(location(key, strconv.Itoa(i)), NotText)
			continue
		}
		values = append(values, node.Value)
		if len(allowed) != 0 {
			positions = append(positions, i)
		}
	}
	if len(allowed) == 0 {
		return values
	}
	valid := values[:0]
	for i, value := range values {
		if !slices.Contains(allowed, value) {
			parent.fail(location(key, strconv.Itoa(positions[i])), NotChoice, allowed...)
			continue
		}
		valid = append(valid, value)
	}
	return valid
}

type Section struct {
	base   *section
	values map[string]*yaml.Node
}

func (reader *Section) Sections(key string, known ...string) []*Section {
	path := location(reader.base.path, key)
	var children []*Section
	for i, node := range reader.base.list(key) {
		child := reader.base.open(node, location(path, strconv.Itoa(i)), known...)
		if child != nil {
			children = append(children, &Section{base: child, values: reader.values})
		}
	}
	return children
}

func (reader *Section) Fail(key string, kind Kind, arguments ...string) {
	if kind != TooLong && kind != TooMany {
		reader.base.fail(key, kind, slices.Clone(arguments)...)
		return
	}
	problem := Problem{Location: location(reader.base.path, key), Kind: kind}
	if len(arguments) != 0 {
		problem.Limit = arguments[0]
	}
	*reader.base.problems = append(*reader.base.problems, problem)
}

func (reader *Section) Err() error {
	problems := *reader.base.problems
	if len(problems) == 0 {
		return nil
	}
	snapshot := slices.Clone(problems)
	for i := range snapshot {
		snapshot[i].Allowed = slices.Clone(snapshot[i].Allowed)
	}
	return &InvalidError{Problems: snapshot}
}

func (reader *Section) Text(key string) *string {
	return reader.base.text(key)
}

func (reader *Section) RequiredText(key string) string {
	return reader.base.required(key)
}

func (reader *Section) RequiredContent(key string) string {
	value := reader.base.requiredValue(key)
	if value == nil {
		return ""
	}
	return *value
}
