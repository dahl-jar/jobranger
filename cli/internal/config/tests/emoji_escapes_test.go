package configtests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

func TestShouldReadEscapePairs(t *testing.T) {
	t.Parallel()
	const pair = `\uD83D\uDE00`
	const face = "\U0001f600"
	for _, tc := range []struct{ name, text, key, want string }{
		{"should decode a pair", `x: "\uD83D\uDE00"`, "x", face},
		{"should decode consecutive pairs", `x: "\uD83D\uDE00\uD800\uDC00"`, "x", face + "\U00010000"},
		{"should decode lowercase digits", `x: "\ud83d\ude00"`, "x", face},
		{"should keep escaped backslashes", `x: "\\uD83D\\uDE00"`, "x", pair},
		{"should keep single quotes literal", `x: '\ud83D\uDe00'`, "x", `\ud83D\uDe00`},
		{"should keep plain text literal", "x: " + pair, "x", pair},
		{"should keep block text literal", "x: |-\n  " + pair, "x", pair},
		{"should ignore escapes in a block header comment", "x: |- # \\ud83d\\ude00\n  " + pair, "x", pair},
		{"should skip a comment", "# " + pair + "\nx: yes", "x", "yes"},
		{"should decode a quoted key", `"\uD83D\uDE00": yes`, face, "yes"},
		{"should keep a plain key literal", pair + ": yes", pair, "yes"},
		{"should preserve a separator in plain text", "x: " + pair + "\u2028b", "x", pair + "\u2028b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openProfile(t, tc.text, tc.key)

			got := reader.Text(tc.key)

			if got == nil || *got != tc.want {
				t.Errorf("Text(%q) = %v, want %q", tc.key, got, tc.want)
			}
			if err := reader.Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShouldLocateEscapeErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		line       int
	}{
		{"should reject a lone half", `x: "\uD83D"`, 1},
		{"should reject reversed halves", `x: "\uDE00\uD83D"`, 1},
		{"should reject a break beside an escape", `x: "\uD83D\uDE00` + "\u2028b\"", 1},
		{"should locate a fault after a pair", `x: "\uD83D\uDE00"` + "\ny: 'unfinished", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := profilePath(t, tc.text)

			_, err := config.OpenFile(path)

			wantProblems(t, err, config.Problem{Location: profileName, Kind: config.NotYAML, Line: tc.line})
		})
	}
}
