package configtests

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	fileName = "config.yaml"
	home     = "/home/reader"
)

func TestShouldKeepFirstLanguage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, want string }{
		{"should prefer first language despite field errors", "language: nb\nlanguage: en\nmodel: {provider: other}", "nb"},
		{"should keep language despite an emoji", "language: nb\n# \U0001F600", "nb"},
		{"should read language below YAML version", "%YAML 1.2\n---\nlanguage: nb", "nb"},
		{"should read language after NEL", "note: a\u0085b\nlanguage: nb", "nb"},
		{"should read language after LS", "note: a\u2028b\nlanguage: nb", "nb"},
		{"should read language after PS", "note: a\u2029b\nlanguage: nb", "nb"},
		{"should ignore missing file", "", ""},
		{"should ignore unsupported language", "language: fr\nlanguage: en", ""},
		{"should ignore malformed document", "language: en\nx: [", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), fileName)
			if tc.text != "" {
				if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			got, ok := config.Language(path)

			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("Language = %q, %t, want %q, %t", got, ok, tc.want, tc.want != "")
			}
		})
	}
}

func parse(t *testing.T, text string) config.Config {
	t.Helper()
	got, err := config.Parse(text, fileName, home)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return got
}

func wantProblems(t *testing.T, err error, want ...config.Problem) {
	t.Helper()
	invalid, ok := errors.AsType[*config.InvalidError](err)
	if !ok {
		t.Fatalf("Parse error = %v, want invalid settings", err)
	}
	if !slices.EqualFunc(invalid.Problems, want, func(got, expected config.Problem) bool {
		return got.Limit == expected.Limit && got.Kind == expected.Kind && got.Line == expected.Line && got.Location == expected.Location && slices.Equal(got.Allowed, expected.Allowed)
	}) {
		t.Errorf("Parse problems = %#v, want %#v", invalid.Problems, want)
	}
}

func TestShouldStopAtDepthLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		depth    int
		problems []config.Problem
	}{
		{"should validate fields within limit", 31, []config.Problem{{Location: "extra", Kind: config.UnknownKey}, {Location: "profile", Kind: config.Required}}},
		{"should reject deeper nesting", 32, []config.Problem{{Location: fileName, Kind: config.NotYAML, Line: 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := "extra: " + strings.Repeat("[", tc.depth) + "x" + strings.Repeat("]", tc.depth)

			_, err := config.Parse(text, fileName, home)

			wantProblems(t, err, tc.problems...)
		})
	}
}

func TestShouldAcceptYAMLVersion(t *testing.T) {
	t.Parallel()
	text := "# %YAML  1.02#c\n\n%YAML  1.02#c\n---\n" + profile

	settings := parse(t, text)

	if settings.Profile.Path != home+"/cv" {
		t.Errorf("path = %q, want %q", settings.Profile.Path, home+"/cv")
	}
}

func TestShouldKeepPrintableText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, path, want string }{
		{"should preserve printable boundaries", "~\u00a0\ufffd\U00010000", "~\u00a0\ufffd\U00010000"},
		{"should keep quoted tab", "'a\tb'", "a\tb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := "profile:\n  path: " + tc.path

			settings := parse(t, text)

			if got := settings.Profile.Path; got != tc.want {
				t.Errorf("path = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldCollectNestedDuplicates(t *testing.T) {
	t.Parallel()
	text := "a: 1\na: {b: 1, b: 2}"

	_, err := config.Parse(text, fileName, home)

	wantProblems(t, err, config.Problem{Location: "a.b", Kind: config.DuplicateKey}, config.Problem{Location: "a", Kind: config.DuplicateKey})
}

func TestShouldStopAtFatalProblem(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		problem    config.Problem
	}{
		{"should reject a picture in a value", "profile:\n  path: a\U0001F600", config.Problem{Location: fileName, Kind: config.PictureSign, Line: 2}},
		{"should reject a comment alone", "# \U0001F600", config.Problem{Location: fileName, Kind: config.PictureSign, Line: 1}},
		{"should reject a picture in a key", "\U0001F600: x", config.Problem{Location: fileName, Kind: config.PictureSign, Line: 1}},
		{"should reject an escaped picture", "profile:\n  path: \"\\U0001F600\"", config.Problem{Location: fileName, Kind: config.PictureSign, Line: 2}},
		{"should replace duplicates with alias", "a: &one 1\na: 2\nb: [*one]", config.Problem{Location: "b.0", Kind: config.AliasUsed}},
		{"should locate fault below YAML version", "%YAML 1.2\n---\nprofile: {path: cv}\nmodel: [\n", config.Problem{Location: fileName, Kind: config.NotYAML, Line: 5}},
		{"should reject YAML 1.4", "%YAML 1.4\n---\nprofile: {path: cv}", config.Problem{Location: fileName, Kind: config.NotYAML, Line: 1}},
		{"should report second document", "a: b\n---\nc: d", config.Problem{Location: fileName, Kind: config.NotYAML, Line: 2}},
		{"should reject complex key", "a: b\n? [x]\n: y", config.Problem{Location: fileName, Kind: config.NotYAML, Line: 2}},
		{"should locate control character", "a: [\nb: x\x01", config.Problem{Location: fileName, Kind: config.NotYAML, Line: 2}},
		{"should locate opening quote", "a: 'text\nmore\n", config.Problem{Location: fileName, Kind: config.NotYAML, Line: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := config.Parse(tc.text, fileName, home)

			wantProblems(t, err, tc.problem)
		})
	}
}

func TestShouldReportFileFaults(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), profileName)

	reader, err := config.OpenFile(path)

	if reader != nil || !errors.Is(err, config.ErrMissing) {
		t.Errorf("missing profile = %v, %v, want nil, ErrMissing", reader, err)
	}
}

var invalidProfiles = []struct {
	name, text string
	problem    config.Problem
}{
	{"should report an alias for \"summary\" : *b c: d", "\"summary\" : *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for 'summary' : *b c: d", "'summary' : *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for it's: *b c: d", "it's: *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for a\"b: *b c: d", "a\"b: *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for x: {a: *b c: d", "x: {a: *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for {a: *b]: d", "{a: *b]: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for x: [{a: *b c: d", "x: [{a: *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 1}},
	{"should report an alias for *b c: d", "y: yes\nx: *b c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *b c d: e", "y: yes\nx: *b c d: e", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *b \"c\": d", "y: yes\nx: *b \"c\": d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *b* c: d", "y: yes\nx: *b* c: d", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *a.b: c", "y: yes\nx: *a.b: c", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *a/b: c", "y: yes\nx: *a/b: c", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *.a: c", "y: yes\nx: *.a: c", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for **bold** x: y", "y: yes\nx: **bold** x: y", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *:", "y: yes\nx: *:", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *'a': b", "y: yes\nx: *'a': b", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should reject *,a", "y: yes\nx: *,a", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject Java *foo: bar", "y: yes\nx: Java *foo: bar", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject x *b c: d", "y: yes\nx: x *b c: d", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject 'x' *b: d", "y: yes\nx: 'x' *b: d", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject \"x: *b\" c: d", "y: yes\nx: \"x: *b\" c: d", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject a: b: *c d: e", "y: yes\nx: a: b: *c d: e", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should report an alias for *missing", "y: yes\nx: *missing", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *bold* text", "y: yes\nx: *bold* text", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *bold*", "y: yes\nx: *bold*", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for [a, *b c]", "y: yes\nx: [a, *b c]", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for *a: b", "y: yes\nx: *a: b", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should reject summary: Java *foo: bar", "y: yes\nsummary: Java *foo: bar", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject x: 'a' *foo: b", "y: yes\nx: 'a' *foo: b", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject x: a, *foo: b", "y: yes\nx: a, *foo: b", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject x: a [*foo: b", "y: yes\nx: a [*foo: b", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should report an alias for x: *foo : b", "y: yes\nx: *foo : b", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should report an alias for x: *æ", "y: yes\nx: *æ", config.Problem{Location: profileName, Kind: config.AliasUsed, Line: 2}},
	{"should reject *", "y: yes\nx: *", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject * x", "y: yes\nx: * x", config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject a surrogate pair in double quotes", "# profile\n" + `summary: "\uD83D\uDE00"`, config.Problem{Location: profileName, Kind: config.NotYAML, Line: 2}},
	{"should reject empty document", "", config.Problem{Location: profileName, Kind: config.NotSection}},
	{"should reject root list", "[]", config.Problem{Location: profileName, Kind: config.NotSection}},
	{"should report duplicate before unknown key", "x: a\nx: b", config.Problem{Location: "x", Kind: config.DuplicateKey}},
}

func TestShouldLocateInvalidProfiles(t *testing.T) {
	t.Parallel()
	for _, tc := range invalidProfiles {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := profilePath(t, tc.text)

			got, err := config.OpenFile(path)

			if got != nil {
				t.Errorf("section = %v, want nil", got)
			}
			wantProblems(t, err, tc.problem)
		})
	}
}

var flowItems = []string{"@angular/core", "%a", "|x", ">x", "\x60x"}

func TestShouldRejectFlowItems(t *testing.T) {
	t.Parallel()
	for _, item := range flowItems {
		t.Run("should reject unquoted "+item, func(t *testing.T) {
			t.Parallel()
			path := profilePath(t, "x: ["+item+"]")

			_, err := config.OpenFile(path, "x")

			wantProblems(t, err, config.Problem{Location: profileName, Kind: config.NotYAML, Line: 1})
		})
	}
}

func TestShouldAcceptFlowItems(t *testing.T) {
	t.Parallel()
	for _, item := range flowItems {
		t.Run("should accept quoted "+item, func(t *testing.T) {
			t.Parallel()
			reader := openProfile(t, "x: [\""+item+"\"]", "x")

			got := reader.StrictTexts("x")

			if !slices.Equal(got, []string{item}) {
				t.Errorf("StrictTexts(x) = %q, want [%q]", got, item)
			}

			err := reader.Err()
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShouldAcceptTrailingTab(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "x: value\t", "x")

	got := reader.Text("x")

	if got == nil || *got != "value" {
		t.Errorf("Text(x) = %v, want value", got)
	}

	err := reader.Err()
	if err != nil {
		t.Fatal(err)
	}
}
