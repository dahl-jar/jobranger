package unicodetexttests

import (
	"fmt"
	"testing"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

func TestShouldExpandDottedI(t *testing.T) {
	t.Parallel()
	if got := unicodetext.Lower("İßÆ"); got != "i\u0307ßæ" {
		t.Errorf("Lower(İßÆ) = %q, want i\u0307ßæ", got)
	}
}

func TestShouldChooseSigmaFromBothNeighbors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should distinguish word endings", "Σ AΣ AΣB ΣΣ AΣ1", "σ aς aσb σς aς1"},
		{"should follow lowercase", "aΣ", "aς"},
		{"should follow titlecase", "ǅΣ", "ǆς"},
		{"should precede lowercase", "AΣb", "aσb"},
		{"should precede an ordinal", "AΣª", "aσª"},
		{"should precede titlecase", "AΣǅ", "aσǆ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := unicodetext.Lower(tc.input); got != tc.want {
				t.Errorf("Lower(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestShouldSkipMarksAroundSigma(t *testing.T) {
	t.Parallel()
	const marks = "\u0301\u20dd\u200d\u02b0^'.:\u00b7\u0387\u055f\u05f4\u2018\u2019\u2024\u2027\ufe13\ufe52\ufe55\uff07\uff0e\uff1a"
	for _, mark := range marks {
		t.Run(fmt.Sprintf("should skip %U", mark), func(t *testing.T) {
			t.Parallel()
			before, after := "A"+string(mark)+"Σ", "AΣ"+string(mark)+"B"
			if got, want := unicodetext.Lower(before), "a"+string(mark)+"ς"; got != want {
				t.Errorf("Lower(%q) = %q, want %q", before, got, want)
			}
			if got, want := unicodetext.Lower(after), "aσ"+string(mark)+"b"; got != want {
				t.Errorf("Lower(%q) = %q, want %q", after, got, want)
			}
		})
	}
}

func TestShouldRecognizeOtherCasedLetters(t *testing.T) {
	t.Parallel()
	for _, letter := range "ªº\u217f\u24e9\U0001f149\U0001f169\U0001f189" {
		t.Run(fmt.Sprintf("should recognize %U", letter), func(t *testing.T) {
			t.Parallel()
			input := string(letter) + "Σ"
			if got, want := unicodetext.Lower(input), string(letter)+"ς"; got != want {
				t.Errorf("Lower(%q) = %q, want %q", input, got, want)
			}
		})
	}
}
