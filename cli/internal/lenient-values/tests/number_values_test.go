package lenientvaluestests

import (
	"fmt"
	"math"
	"testing"

	lenientvalues "github.com/dahl-jar/jobranger/cli/internal/lenient-values"
)

func TestShouldReadSignedDecimalValues(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]float64{
		"\u0085+.5e1 ": 5, "-3.": -3, "1e-400": 0, "1e400": math.Inf(1),
		"-InFiNiTy": math.Inf(-1), "+NaN": math.NaN(), "-nan": math.NaN(),
		"1_.5": 1.5, "1._5": 1.5, "1e_5": 100000, "i_nf": math.Inf(1), "na_n": math.NaN(),
	} {
		t.Run(fmt.Sprintf("should read %q as %g", input, want), func(t *testing.T) {
			t.Parallel()

			got, ok := lenientvalues.Number(input)

			assertNumber(t, got, ok, want)
		})
	}
}

func assertNumber(t *testing.T, got float64, ok bool, want float64) {
	t.Helper()
	if !ok || got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
		t.Errorf("Number = (%g, %t), want (%g, true)", got, ok, want)
	}
}

func TestShouldRejectMalformedNumbers(t *testing.T) {
	t.Parallel()
	for _, input := range []string{"", ".", "1e", "0x1p2", "١", "\x1c1", "_1", "1_", "1__0", " 1_0 ", "a_b"} {
		t.Run(fmt.Sprintf("should reject %q", input), func(t *testing.T) {
			t.Parallel()

			got, ok := lenientvalues.Number(input)

			if ok || got != 0 {
				t.Errorf("Number(%q) = (%g, %t), want (0, false)", input, got, ok)
			}
		})
	}
}
