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
		{"should read language below YAML version", "%YAML 1.2\n---\nlanguage: nb", "nb"},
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
		return got.Kind == expected.Kind && got.Line == expected.Line && got.Location == expected.Location && slices.Equal(got.Allowed, expected.Allowed)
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
		{"should keep quoted tab", "'a\tb'", "a\tb"},
		{"should keep supplementary character", "a\U0001F600", "a\U0001F600"},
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
