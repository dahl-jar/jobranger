package matching

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"unicode/utf8"

	lenientvalues "github.com/dahl-jar/jobranger/cli/internal/lenient-values"
)

type answerFields map[string]jsontext.Value

const (
	maxAnswerDepth = 64
	fromStorage    = true
	fromReply      = false
)

func answerDecoder(raw []byte) *jsontext.Decoder {
	return jsontext.NewDecoder(bytes.NewReader(raw), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
}

func readDocument(text string) (answerFields, bool) {
	if !utf8.ValidString(text) {
		return nil, false
	}
	raw := []byte(text)
	decoder := answerDecoder(raw)
	first, err := decoder.ReadToken()
	if err != nil || first.Kind() != '{' {
		return nil, false
	}
	for decoder.StackDepth() > 0 {
		if _, err := decoder.ReadToken(); err != nil || decoder.StackDepth() > maxAnswerDepth {
			return nil, false
		}
	}
	if _, err := decoder.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	return readObject(raw)
}

func readObject(raw jsontext.Value) (answerFields, bool) {
	decoder := answerDecoder(raw)
	first, err := decoder.ReadToken()
	if err != nil || first.Kind() != '{' {
		return nil, false
	}
	fields := make(answerFields)
	for decoder.PeekKind() != '}' {
		name, err := decoder.ReadValue()
		if err != nil {
			return nil, false
		}
		key, ok := readString(name)
		if !ok {
			return nil, false
		}
		value, err := decoder.ReadValue()
		if err != nil {
			return nil, false
		}
		fields[key] = value.Clone()
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, false
	}
	return fields, true
}

func readArray(raw jsontext.Value) ([]jsontext.Value, bool) {
	decoder := answerDecoder(raw)
	first, err := decoder.ReadToken()
	if err != nil || first.Kind() != '[' {
		return nil, false
	}
	items := []jsontext.Value{}
	for decoder.PeekKind() != ']' {
		item, err := decoder.ReadValue()
		if err != nil {
			return nil, false
		}
		items = append(items, item.Clone())
	}
	if _, err := decoder.ReadToken(); err != nil {
		return nil, false
	}
	return items, true
}

func readString(raw jsontext.Value) (string, bool) {
	if raw.Kind() != '"' {
		return "", false
	}
	text, err := jsontext.AppendUnquote(nil, raw)
	return string(text), err == nil
}

func optionalString(raw jsontext.Value) (*string, bool) {
	if raw.Kind() == 'n' {
		return nil, true
	}
	text, ok := readString(raw)
	if !ok {
		return nil, false
	}
	return &text, true
}

func readStrings(raw jsontext.Value) ([]string, bool) {
	items, ok := readArray(raw)
	if !ok {
		return nil, false
	}
	texts := make([]string, len(items))
	for i, item := range items {
		text, ok := readString(item)
		if !ok {
			return nil, false
		}
		texts[i] = text
	}
	return texts, true
}

func readFlag(raw jsontext.Value, stored bool) (bool, bool) {
	switch {
	case raw.Kind() == 't':
		return true, true
	case raw.Kind() == 'f':
		return false, true
	}
	if stored {
		return false, false
	}
	switch {
	case raw.Kind() == '"':
		if text, ok := readString(raw); ok {
			return lenientvalues.Flag(text)
		}
	case raw.Kind() == '0':
		if number, ok := lenientvalues.Number(string(raw)); ok {
			return lenientvalues.FlagOf(number)
		}
	}
	return false, false
}

func readYears(raw jsontext.Value, stored bool) (*float64, bool) {
	if raw.Kind() == 'n' {
		return nil, true
	}
	if stored && raw.Kind() != '0' {
		return nil, false
	}
	var text string
	switch {
	case raw.Kind() == 't':
		return new(1.0), true
	case raw.Kind() == 'f':
		return new(0.0), true
	case raw.Kind() == '0':
		text = string(raw)
	case raw.Kind() == '"':
		value, ok := readString(raw)
		if !ok {
			return nil, false
		}
		text = value
	default:
		return nil, false
	}
	number, ok := lenientvalues.Number(text)
	if !ok {
		return nil, false
	}
	return &number, true
}
