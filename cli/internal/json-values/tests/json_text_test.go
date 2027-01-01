package jsonvaluestests

import (
	"math"
	"testing"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

func TestShouldPreserveUnicodeInQuotedText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should escape special json characters", "\"\\\n\r\t\b\f\x1b/<>&\x7f\u2028\u2029Å", "[\"\\\"\\\\\\n\\r\\t\\b\\f\\u001b/<>&\x7f\u2028\u2029Å\""},
		{"should replace an invalid byte", "\xff", "[\"\ufffd\""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := jsonvalues.AppendString([]byte("["), tc.input)

			if string(got) != tc.want {
				t.Errorf("AppendString for %q = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestShouldKeepDecimalNotationWithinRange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		number float64
		want   string
	}{
		{"should preserve negative zero", math.Copysign(0, -1), "v=-0.0"},
		{"should add a fraction to three", 3, "v=3.0"},
		{"should keep fractional digits", 0.125, "v=0.125"},
		{"should include the lower limit", 1e-4, "v=0.0001"},
		{"should pad a small exponent", -1e-5, "v=-1e-05"},
		{"should expand a quadrillion", 1e15, "v=1000000000000000.0"},
		{"should exclude the upper limit", -1e16, "v=-1e+16"},
		{"should keep three exponent digits", 1.5e300, "v=1.5e+300"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := jsonvalues.AppendNumber([]byte("v="), tc.number)

			if string(got) != tc.want {
				t.Errorf("AppendNumber for %g = %q, want %q", tc.number, got, tc.want)
			}
		})
	}
}
