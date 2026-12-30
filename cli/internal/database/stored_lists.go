package database

import (
	"database/sql"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"strings"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const maxListDepth = 64

func FormatList(items []string) string {
	return string(jsonvalues.AppendStrings(nil, items, ", "))
}

func QueryList(items []string) string {
	return string(jsonvalues.AppendStrings(nil, items, ","))
}

func ParseList(text sql.NullString) []string {
	if !text.Valid {
		return []string{}
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(text.String), &items); err != nil || !withinListDepth(text.String) {
		return []string{}
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := listItem(item)
		if !ok {
			return []string{}
		}
		values = append(values, value)
	}
	return values
}

func withinListDepth(text string) bool {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		switch token {
		case json.Delim('['), json.Delim('{'):
			depth++
			if depth > maxListDepth {
				return false
			}
		case json.Delim(']'), json.Delim('}'):
			depth--
		}
	}
}

func listItem(item json.RawMessage) (string, bool) {
	if item[0] != '"' {
		return string(item), true
	}
	decoded, err := jsontext.AppendUnquote(nil, item)
	if err != nil {
		return "", false
	}
	return string(decoded), true
}
