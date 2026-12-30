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
