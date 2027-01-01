package configtests

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const profileName = "profile.yaml"

func profilePath(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), profileName)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func openProfile(t *testing.T, text string, keys ...string) *config.Section {
	t.Helper()
	reader, err := config.OpenFile(profilePath(t, text), keys...)
	if err != nil {
		t.Fatalf("OpenFile(%q): %v", text, err)
	}
	return reader
}

var hiddenBreaks = []struct{ name, mark, folded string }{
	{"NEL", "\u0085", " "},
	{"LS", "\u2028", "\u2028"},
	{"PS", "\u2029", "\u2029"},
}

func TestShouldFoldQuotedBreaks(t *testing.T) {
	t.Parallel()
	for _, tc := range hiddenBreaks {
		t.Run("should fold quoted "+tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openProfile(t, "x: 'a"+tc.mark+"b'", "x")
			want := "a" + tc.folded + "b"

			got := reader.Text("x")

			if got == nil || *got != want {
				t.Errorf("Text(x) = %v, want %q", got, want)
			}

			err := reader.Err()
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShouldKeepPhysicalLines(t *testing.T) {
	t.Parallel()
	for _, mark := range hiddenBreaks {
		for _, tc := range []struct {
			name, text string
			line       int
		}{
			{"should reject joined fields", "summary: s" + mark.mark + "professional_years: 1\n", 1},
			{"should locate flow item", "x: a" + mark.mark + "b\ny: [@bad]", 2},
			{"should locate control", "x: a" + mark.mark + "b\ny: \x01", 2},
		} {
			t.Run(tc.name+" with "+mark.name, func(t *testing.T) {
				t.Parallel()
				path := profilePath(t, tc.text)

				_, err := config.OpenFile(path)

				checkBreakLine(t, err, tc.line)
			})
		}
	}
}

func TestShouldAllowTrailingBreaks(t *testing.T) {
	t.Parallel()
	for _, tc := range hiddenBreaks {
		t.Run("should allow trailing "+tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openProfile(t, "summary: s"+tc.mark+"\nprofessional_years: 1\n", "summary", "professional_years")

			got := reader.Text("summary")

			if got == nil || *got != "s" {
				t.Errorf("summary = %v, want s", got)
			}

			years, ok := reader.LenientNumber("professional_years")

			if !ok || years != 1 {
				t.Errorf("years = %v, %t, want 1, true", years, ok)
			}

			err := reader.Err()
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShouldRejectMisplacedBreaks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		line       int
	}{
		{"should reject a break below an anchor comment", "about: &a # x\n  'x\u2028y'", 2},
		{"should reject an initial untagged break", "x: \u2028a", 1},
		{"should reject a break after an escaped quote", "x: \"a\\\"b\u2028c\"", 1},
		{"should reject a break inside a block", "x: |\n  a\u2028b\n", 2},
		{"should reject a break after a block", "x: |\n  a\n\u2028\nz: b", 3},
		{"should reject a break in a final block", "x: |\n  a\u2028b", 2},
		{"should reject a break before the first key", "\u2028x: a", 1},
		{"should reject inline comment break", "a: 1 # x\u2028y", 1},
		{"should reject comment break", "# c\u2028x", 1},
		{"should reject literal break", "a: |\n  x\u2028\n", 2},
		{"should reject multiline plain break", "a: x\u2028y\n  z", 1},
		{"should reject multiline quoted break", "a: 'x\u2028\n  y'", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := profilePath(t, tc.text)

			_, err := config.OpenFile(path)

			checkBreakLine(t, err, tc.line)
		})
	}
}

func TestShouldFoldBreakRuns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, want string }{
		{"should keep an empty literal", "x: |+\n    \u2028", ""},
		{"should keep an empty folded value", "x: >+\n    \u2028", ""},
		{"should clip an empty line", "x: |\n\n    \u2028", ""},
		{"should keep two empty lines", "x: |+\n\n\n    \u2028", "\n\n"},
		{"should strip a literal separator", "x: |-\n    \u2028", ""},
		{"should read an empty anchored literal", "x: &a |\n    \u2029", ""},
		{"should strip a tagged folded break", "x: ! >-\n    \u0085", ""},
		{"should read two folded string separators", "x: !!str >\n    \u2028\u2028", ""},
		{"should preserve a break after a full tag", "x: !<tag:yaml.org,2002:str> x\u2028y", "x\u2028y"},
		{"should keep a line separator after a tag", "x: ! \u2028a", "\u2028a"},
		{"should fold a next line after an anchor", "x: &x \u0085a", " a"},
		{"should keep a paragraph separator after an anchor", "x: &x \u2029a", "\u2029a"},
		{"should keep a break after an apostrophe", "x: 'it''s\u2028b'", "it's\u2028b"},
		{"should fold separate breaks", "x: a\u0085b\u0085c", "a b c"},
		{"should fold a break after an empty block", "y: |\nx: a\u2028b\n", "a\u2028b"},
		{"should fold a break after a block", "y: |\n  first\nx: a\u2028b\n", "a\u2028b"},
		{"should fold a break before a final block", "x: a\u2028b\ny: |\n  last", "a\u2028b"},
		{"should fold a break after a literal backslash", "y: 'a\\'\nx: a\u2028b", "a\u2028b"},
		{"should fold spaced breaks", "x: a \u0085 \u0085 b", "a\nb"},
		{"should omit initial NEL", "x: a\u0085 \u2028b", "a\u2028b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openProfile(t, tc.text, "x", "y")

			got := reader.Text("x")

			if got == nil || *got != tc.want {
				t.Errorf("Text(x) = %v, want %q", got, tc.want)
			}

			err := reader.Err()
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShouldPreserveEscapedMarkers(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "x: \"a\\x80b\"\ny: a\u2028\u0085b", "x", "y")

	got := reader.Text("x")

	if got == nil || *got != "a\u0080b" {
		t.Errorf("escaped marker = %v, want U+0080 between a and b", got)
	}

	got = reader.Text("y")

	if got == nil || *got != "a\u2028\nb" {
		t.Errorf("physical breaks = %v, want LS and LF between a and b", got)
	}

	err := reader.Err()
	if err != nil {
		t.Fatal(err)
	}
}

func checkBreakLine(t *testing.T, err error, line int) {
	t.Helper()
	wantProblems(t, err, config.Problem{Location: profileName, Kind: config.NotYAML, Line: line})
}

func TestShouldKeepListBreaksAfterComments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, summary string }{
		{"should skip a tag comment", "!\n  # note\n  \"a\""},
		{"should skip a quote in an anchor comment", "&a # it's here\n  'a'"},
		{"should skip both comment lines", "&a # first\n  # second\n  \"a\""},
		{"should read a block below an anchor comment", "&a # note\n  |-\n    a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := "summary: " + tc.summary + "\nlanguages: [x\u2028y]"
			reader := openProfile(t, text, "summary", "languages")

			summary := reader.Text("summary")
			languages := reader.StrictTexts("languages")

			if summary == nil || *summary != "a" {
				t.Errorf("summary = %v, want a", summary)
			}
			if !slices.Equal(languages, []string{"x\u2028y"}) {
				t.Errorf("languages = %q, want [x\\u2028y]", languages)
			}
			if err := reader.Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
