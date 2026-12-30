package config

import (
	"strconv"

	lenientvalues "github.com/dahl-jar/jobranger/cli/internal/lenient-values"
)

func (reader *Section) fieldValue(key string) (yamlValue, bool) {
	if _, ok := reader.base.fields[key]; !ok {
		return yamlValue{}, false
	}
	return scalarValue(reader.values[location(reader.base.path, key)]), true
}

func (reader *Section) RequiredStrictText(key string) (string, bool) {
	value, present := reader.fieldValue(key)
	if !present {
		reader.base.fail(key, Required)
		return "", false
	}
	if value.kind != textValue {
		reader.base.fail(key, NotText)
		return "", false
	}
	return value.text, true
}

func (reader *Section) StrictText(key string) *string {
	value, present := reader.fieldValue(key)
	if !present || value.kind == nullValue {
		return nil
	}
	if value.kind != textValue {
		reader.base.fail(key, NotText)
		return nil
	}
	return new(value.text)
}

func (reader *Section) StrictTexts(key string) []string {
	var texts []string
	for i := range reader.base.list(key) {
		item := location(key, strconv.Itoa(i))
		value := scalarValue(reader.values[location(reader.base.path, item)])
		if value.kind != textValue {
			reader.base.fail(item, NotText)
			continue
		}
		texts = append(texts, value.text)
	}
	return texts
}

func (reader *Section) LenientNumber(key string) (float64, bool) {
	value, present := reader.fieldValue(key)
	if !present {
		reader.base.fail(key, Required)
		return 0, false
	}
	if value.kind == numberValue {
		return value.number, true
	}
	if value.kind == textValue {
		if number, ok := lenientvalues.Number(value.text); ok {
			return number, true
		}
	}
	reader.base.fail(key, NotNumber)
	return 0, false
}

func (reader *Section) LenientFlag(key string) bool {
	value, present := reader.fieldValue(key)
	if !present {
		return false
	}
	var flag, ok bool
	switch value.kind {
	case numberValue:
		flag, ok = lenientvalues.FlagOf(value.number)
	case textValue:
		flag, ok = lenientvalues.Flag(value.text)
	case nullValue, otherValue:
		ok = false
	}
	if !ok {
		reader.base.fail(key, NotBoolean)
		return false
	}
	return flag
}
