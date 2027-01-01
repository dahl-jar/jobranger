package matching

import (
	"encoding/json/jsontext"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
	lenientvalues "github.com/dahl-jar/jobranger/cli/internal/lenient-values"
)

type answerFields = jsonvalues.Fields

const (
	fromStorage = true
	fromReply   = false
)

func readDocument(text string) (answerFields, bool) {
	value, ok := jsonvalues.ReadDocument([]byte(text))
	if !ok {
		return nil, false
	}
	return readObject(value)
}

func readObject(raw jsontext.Value) (answerFields, bool) {
	return jsonvalues.ReadFields(raw)
}

func readArray(raw jsontext.Value) ([]jsontext.Value, bool) {
	return jsonvalues.ReadItems(raw)
}

func readString(raw jsontext.Value) (string, bool) {
	return jsonvalues.ReadString(raw)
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
