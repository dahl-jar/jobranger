package jsonvalues

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"unicode/utf8"
)

type Fields map[string]jsontext.Value

const maxDepth = 64

func decoder(raw []byte) *jsontext.Decoder {
	return jsontext.NewDecoder(bytes.NewReader(raw), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
}

func ReadDocument(body []byte) (jsontext.Value, bool) {
	if !utf8.Valid(body) {
		return nil, false
	}
	reader := decoder(body)
	for {
		if _, err := reader.ReadToken(); err != nil || reader.StackDepth() > maxDepth {
			return nil, false
		}
		if reader.StackDepth() == 0 {
			break
		}
	}
	if _, err := reader.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	return bytes.TrimSpace(body), true
}

func ReadFields(raw jsontext.Value) (Fields, bool) {
	reader := decoder(raw)
	first, err := reader.ReadToken()
	if err != nil || first.Kind() != '{' {
		return nil, false
	}
	fields := make(Fields)
	for reader.PeekKind() != '}' {
		name, err := reader.ReadValue()
		if err != nil {
			return nil, false
		}
		key, ok := ReadString(name)
		if !ok {
			return nil, false
		}
		value, err := reader.ReadValue()
		if err != nil {
			return nil, false
		}
		fields[key] = value.Clone()
	}
	if _, err := reader.ReadToken(); err != nil {
		return nil, false
	}
	return fields, true
}

func ReadItems(raw jsontext.Value) ([]jsontext.Value, bool) {
	reader := decoder(raw)
	first, err := reader.ReadToken()
	if err != nil || first.Kind() != '[' {
		return nil, false
	}
	items := []jsontext.Value{}
	for reader.PeekKind() != ']' {
		item, err := reader.ReadValue()
		if err != nil {
			return nil, false
		}
		items = append(items, item.Clone())
	}
	if _, err := reader.ReadToken(); err != nil {
		return nil, false
	}
	return items, true
}

func ReadString(raw jsontext.Value) (string, bool) {
	if raw.Kind() != '"' {
		return "", false
	}
	text, err := jsontext.AppendUnquote(nil, raw)
	return string(text), err == nil
}

func (fields Fields) Text(name string) (string, bool) {
	return ReadString(fields[name])
}

func (fields Fields) FilledText(name string) (string, bool) {
	text, ok := fields.Text(name)
	return text, ok && len(text) > 0
}

func (fields Fields) Fields(name string) (Fields, bool) {
	return ReadFields(fields[name])
}

func (fields Fields) Items(name string) []Fields {
	items, ok := ReadItems(fields[name])
	if !ok {
		return nil
	}
	var objects []Fields
	for _, item := range items {
		if object, ok := ReadFields(item); ok {
			objects = append(objects, object)
		}
	}
	return objects
}
