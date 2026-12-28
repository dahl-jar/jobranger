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
	switch node.Value {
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

func (parent section) required(key string) string {
	if missing(parent.fields[key]) {
		parent.fail(key, Required)
		return ""
	}
	value := parent.text(key)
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
	for i, node := range nodes {
		if node.Kind != yaml.ScalarNode || missing(node) {
			parent.fail(location(key, strconv.Itoa(i)), NotText)
			continue
		}
		values = append(values, node.Value)
	}
	if len(allowed) == 0 {
		return values
	}
	valid := values[:0]
	for i, value := range values {
		if !slices.Contains(allowed, value) {
			parent.fail(location(key, strconv.Itoa(i)), NotChoice, allowed...)
			continue
		}
		valid = append(valid, value)
	}
	return valid
}
