package configtests

import (
	"slices"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	pair     = `\uD83D\uDE00`
	alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	face     = "\U0001f600"
	numbered = "A0B0C0D0E0F0G0H0I0J0K0L0M0N0O0P0Q0R0S0T0U0V0W0X0Y0Z0a0b0c0d0e0f0g0h0i0j0k0l0m0n0o0p0q0r0s0t0u0v0w0x0y0z0"
)

func TestShouldReadEscapePairs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, key, want string }{
		{"should read an anchor beside the alphabet", `about: &a\uD83D\uDE00 "\uD83D\uDE00" # ` + alphabet, "about", face},
		{"should preserve numbered letters", `x: "` + numbered + pair + `"`, "x", numbered + face},
		{"should allow a separator after A", "x: \"A x\u2028y\" # " + pair, "x", "A x\u2028y"},
		{"should preserve an escaped digit after A", `x: "A\x30000000000\uD83D\uDE00"`, "x", "A0000000000" + face},
		{"should preserve A before a continuation", "x: \"A\\\n  00000000000" + pair + "\"", "x", "A00000000000" + face},
		{"should decode after all ASCII letters", `about: "` + alphabet + ` \uD83D\uDE00"`, "about", alphabet + " " + face},
		{"should decode after all ASCII letters in a comment", "# " + alphabet + "\n" + `about: "\uD83D\uDE00"`, "about", face},
		{"should skip literal and escaped fallback letters", `about: "` + alphabet + ` 一00000000000\u4E0100000000000 \uD83D\uDE00"`, "about", alphabet + " 一00000000000丁00000000000 " + face},
		{"should keep controls before a pair", `x: "\x83\x83x\uD83D\uDE00"`, "x", "\u0083\u0083x" + face},
		{"should keep controls between and after pairs", `x: "\uD83D\uDE00\x83\x83\uD800\uDC00\x83\x83"`, "x", face + "\u0083\u0083\U00010000\u0083\u0083"},
		{"should keep literal control spelling", `x: "\\x83\uD83D\uDE00"`, "x", `\x83` + face},
		{"should skip an anchor comment", "about: &note # " + pair + "\n  '\\uD800\\uDC00'", "about", `\uD800\uDC00`},
		{"should skip a tag comment", "about: ! # " + pair + "\n  '\\uD800\\uDC00'", "about", `\uD800\uDC00`},
		{"should skip a comment before plain text", "about: &note # " + pair + "\n  \\uD800\\uDC00", "about", `\uD800\uDC00`},
		{"should skip two comments", "x: &a # it's " + pair + "\n  # " + pair + "\n  '\\ud800\\udc00'", "x", `\ud800\udc00`},
		{"should accept a pair in an anchor", `about: &a\uD83D\uDE00 "x \uD83D\uDE00"`, "about", "x " + face},
		{"should keep ASCII lookalikes", `x: "A00000000000\u004100000000000\u004200000000000\U0000004300000000000\x4400000000000\uD83D\uDE00"`, "x", "A00000000000A00000000000B00000000000C00000000000D00000000000" + face},
		{"should preserve marker lookalikes", `x: "一00000000000\u4E0000000000000\u4e0100000000000\U00004E0200000000000\uD83D\uDE00"`, "x", "一00000000000一00000000000丁00000000000丂00000000000" + face},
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

func TestShouldReadEscapePairsInFlowLists(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, `x: ["\x83\x83\uD800\uDC00", '\uD83D\uDE00']`, "x")
	want := []string{"\u0083\u0083\U00010000", `\uD83D\uDE00`}

	got := reader.StrictTexts("x")

	if !slices.Equal(got, want) {
		t.Errorf("StrictTexts(x) = %q, want %q", got, want)
	}
	if err := reader.Err(); err != nil {
		t.Fatal(err)
	}
}
