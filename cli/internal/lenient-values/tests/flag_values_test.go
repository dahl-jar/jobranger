package lenientvaluestests

import (
	"fmt"
	"math"
	"testing"

	lenientvalues "github.com/dahl-jar/jobranger/cli/internal/lenient-values"
)

func TestShouldReadFlagWordsWithoutPadding(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		inputs       []string
		value, valid bool
	}{
		{[]string{"1", "T", "y", "On", "YES", "True"}, true, true},
		{[]string{"0", "F", "n", "No", "OFF", "False"}, false, true},
		{[]string{" yes", "yeſ", "falſe", "2", ""}, false, false},
	} {
		for _, input := range tc.inputs {
			t.Run(flagName(fmt.Sprintf("%q", input), tc.value, tc.valid), func(t *testing.T) {
				t.Parallel()

				got, ok := lenientvalues.Flag(input)

				if got != tc.value || ok != tc.valid {
					t.Errorf("Flag(%q) = (%t, %t), want (%t, %t)", input, got, ok, tc.value, tc.valid)
				}
			})
		}
	}
}

func TestShouldAcceptOnlyBinaryFlags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		number       float64
		value, valid bool
	}{
		{1, true, true},
		{0, false, true},
		{math.Copysign(0, -1), false, true},
		{0.5, false, false},
		{-1, false, false},
		{math.NaN(), false, false},
		{math.Inf(1), false, false},
	} {
		t.Run(flagName(fmt.Sprintf("%g", tc.number), tc.value, tc.valid), func(t *testing.T) {
			t.Parallel()

			got, ok := lenientvalues.FlagOf(tc.number)

			if got != tc.value || ok != tc.valid {
				t.Errorf("FlagOf(%g) = (%t, %t), want (%t, %t)", tc.number, got, ok, tc.value, tc.valid)
			}
		})
	}
}

func flagName(input string, value, valid bool) string {
	if !valid {
		return "should reject " + input
	}
	return fmt.Sprintf("should read %s as %t", input, value)
}
