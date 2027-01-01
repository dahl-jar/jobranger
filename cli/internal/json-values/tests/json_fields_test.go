package jsonvaluestests

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

func TestShouldRejectBrokenDocuments(t *testing.T) {
	t.Parallel()
	limit := strings.Repeat("[", 64) + "0" + strings.Repeat("]", 64)
	for _, tc := range []struct{ name, body, want string }{
		{"accept 64 levels", limit, limit},
		{"trim a scalar", " \t1e400\n", "1e400"},
		{"reject 65 levels", "[" + limit + "]", ""},
		{"reject empty input", "", ""},
		{"reject invalid UTF-8", "\"\xff\"", ""},
		{"reject BOM", "\ufeff{}", ""},
		{"reject comments", "/*x*/{}", ""},
		{"reject trailing commas", "[1,]", ""},
		{"reject two roots", "{}{}", ""},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()

			value, ok := jsonvalues.ReadDocument([]byte(tc.body))

			if ok != (tc.want != "") || string(value) != tc.want {
				t.Errorf("ReadDocument = %q, %t; want %q", value, ok, tc.want)
			}
		})
	}
}

func documentFields(t *testing.T, body string) jsonvalues.Fields {
	t.Helper()
	value, ok := jsonvalues.ReadDocument([]byte(body))
	if !ok {
		t.Fatal("rejected document", body)
	}
	fields, ok := jsonvalues.ReadFields(value)
	if !ok {
		t.Fatal("rejected fields", body)
	}
	return fields
}

func TestShouldKeepLastExactField(t *testing.T) {
	t.Parallel()
	fields := documentFields(t, `{"x":{"a":1},"X":"B","\u0078":{"b":1},"n":1e400}`)

	nested, ok := fields.Fields("x")
	text, hasText := fields.Text("X")

	if !ok || len(nested) != 1 || string(nested["b"]) != "1" {
		t.Errorf("x = %s, want only b:1", nested)
	}
	if !hasText || text != "B" || string(fields["n"]) != "1e400" {
		t.Errorf("want X=B and n=1e400, got %s", fields)
	}
}

func TestShouldIgnoreBrokenStrings(t *testing.T) {
	t.Parallel()
	fields := documentFields(t, `{"x":"\ud800","y":"\ud83d\ude00","z":" ","empty":""}`)

	_, hasSurrogate := fields.Text("x")
	pair, hasPair := fields.Text("y")
	space, hasSpace := fields.FilledText("z")
	empty, hasEmpty := fields.Text("empty")
	_, filled := fields.FilledText("empty")

	if hasSurrogate {
		t.Error("accepted lone surrogate")
	}
	if !hasPair || pair != "\U0001F600" {
		t.Errorf("surrogate pair = %q, %t", pair, hasPair)
	}
	if !hasSpace || space != " " {
		t.Errorf("space = %q, %t", space, hasSpace)
	}
	if !hasEmpty || empty != "" {
		t.Errorf("empty string = %q, %t", empty, hasEmpty)
	}
	if filled {
		t.Error("empty string counted as filled")
	}
}

func TestShouldKeepOnlyObjects(t *testing.T) {
	t.Parallel()
	fields := documentFields(t, `{"a":[0,{"b":"c"},null,{}],"number":1,"nothing":null}`)

	items, ok := jsonvalues.ReadItems(fields["a"])

	if !ok || len(items) != 4 || string(items[0]) != "0" || string(items[2]) != "null" {
		t.Errorf("raw items = %s, %t", items, ok)
	}

	objects := fields.Items("a")

	if len(objects) != 2 || string(objects[0]["b"]) != `"c"` || len(objects[1]) != 0 {
		t.Errorf("objects = %s", objects)
	}
	if len(fields.Items("missing"))+len(fields.Items("number"))+len(fields.Items("nothing")) != 0 {
		t.Error("non-array returned objects")
	}
}

func TestShouldRejectWrongValueKinds(t *testing.T) {
	t.Parallel()

	_, acceptsArray := jsonvalues.ReadFields(jsontext.Value("[]"))
	_, acceptsObject := jsonvalues.ReadItems(jsontext.Value("{}"))
	_, acceptsNumber := jsonvalues.ReadString(jsontext.Value("0"))

	if acceptsArray {
		t.Error("accepted array as object")
	}
	if acceptsObject {
		t.Error("accepted object as array")
	}
	if acceptsNumber {
		t.Error("accepted number as string")
	}
}
