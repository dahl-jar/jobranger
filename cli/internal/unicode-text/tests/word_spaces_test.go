package unicodetexttests

import (
	"testing"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

func TestShouldKeepSpacesInsideTrimmedText(t *testing.T) {
	t.Parallel()

	got := unicodetext.TrimSpace("\x1c A\t B \x1f")

	if got != "A\t B" {
		t.Errorf("TrimSpace = %q, want A\\t B", got)
	}
}

func TestShouldJoinWordsWithOneSpace(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should join across mixed separators", "\u0085A\x1d\x1e\tB\u3000", "A B"},
		{"should remove a lone separator", "\x1c", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := unicodetext.CollapseSpace(tc.input)

			if got != tc.want {
				t.Errorf("CollapseSpace(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
