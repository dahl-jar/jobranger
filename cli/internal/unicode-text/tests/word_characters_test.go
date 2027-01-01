package unicodetexttests

import (
	"testing"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

func TestShouldRecognizeWordCharacters(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		input rune
		want  bool
	}{
		{"should accept Cyrillic U+1C89", '\u1c89', true},
		{"should accept a supplementary letter", '\U00010400', true},
		{"should accept a superscript number", '²', true},
		{"should accept underscore", '_', true},
		{"should reject a combining accent", '\u0301', false},
		{"should reject hyphen", '-', false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := unicodetext.IsWord(tc.input)

			if got != tc.want {
				t.Errorf("IsWord(%q) = %t, want %t", tc.input, got, tc.want)
			}
		})
	}
}

func TestShouldLocatePictureSigns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		line       int
	}{
		{"should locate the first face", "a\nb\n\U0001F600\n\U0001F600", 3},
		{"should reject a flag", "\U0001F1F3\U0001F1F4", 1},
		{"should reject a keycap", "1\uFE0F\u20E3", 1},
		{"should reject a check mark", "\u2713", 1},
		{"should reject a star", "\u2B50", 1},
		{"should reject a phone", "\u260E", 1},
		{"should reject copyright", "\u00A9", 1},
		{"should reject trademark", "\u2122", 1},
		{"should allow letters and marks", "æøåa\u030A", 0},
		{"should allow C sharp", "C#", 0},
		{"should allow an asterisk", "*", 0},
		{"should allow a digit", "1", 0},
		{"should allow a bullet", "\u2022", 0},
		{"should allow a black circle", "\u25CF", 0},
		{"should allow an arrow", "\u2192", 0},
		{"should allow degrees", "\u00B0", 0},
		{"should allow a music sharp", "C\u266F", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := unicodetext.PictureLine(tc.text); got != tc.line {
				t.Errorf("PictureLine(%q) = %d, want %d", tc.text, got, tc.line)
			}
		})
	}
}
