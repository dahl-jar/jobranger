package unicodetexttests

import (
	"testing"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

func TestShouldKeepWholeCharactersAtLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, input string
		limit       int
		want        string
	}{
		{"should keep a supplementary letter intact", "Å\U00010400x", 2, "Å\U00010400"},
		{"should keep shorter text", "a", 2, "a"},
		{"should return nothing at zero", "a", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := unicodetext.Head(tc.input, tc.limit)

			if got != tc.want {
				t.Errorf("Head(%q, %d) = %q, want %q", tc.input, tc.limit, got, tc.want)
			}
		})
	}
}

func TestShouldEndShortenedTextAtWordBreak(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, input string
		limit       int
		want        string
	}{
		{"should keep an exact fit", "a b", 3, "a b"},
		{"should drop the last word before trailing space", "a b cd", 5, "a…"},
		{"should trim leading spaces on a single fragment", "  Åβxyz", 5, "Åβ…"},
		{"should remove punctuation before a separator", "x,;:-\x1cÅzz", 8, "x…"},
		{"should retain a punctuation only fragment", "---xy", 4, "---…"},
		{"should reserve the only character for an ellipsis", "ab", 1, "…"},
		{"should mark overflow at zero", "ab", 0, "…"},
		{"should keep empty text at zero", "", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := unicodetext.CutAtWord(tc.input, tc.limit)

			if got != tc.want {
				t.Errorf("CutAtWord(%q, %d) = %q, want %q", tc.input, tc.limit, got, tc.want)
			}
		})
	}
}
