package configtests

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

func openValue(t *testing.T, value string) *config.Section {
	t.Helper()
	text := "{}"
	if value != "" {
		text = "x: " + value + "\n"
	}
	return openProfile(t, text, "x")
}

func TestShouldRequireText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value, want string
		problem           config.Kind
	}{
		{"should require a missing field", "", "", config.Required},
		{"should reject null", "null", "", config.NotText},
		{"should reject a boolean", "true", "", config.NotText},
		{"should reject an integer", "017", "", config.NotText},
		{"should reject a date", "2026-01-01", "", config.NotText},
		{"should reject tagged text", "!!str abc", "", config.NotText},
		{"should reject tagged quotes", "!!str 'abc'", "", config.NotText},
		{"should resolve a nonspecific tag", "! true", "", config.NotText},
		{"should reject a mapping", "{}", "", config.NotText},
		{"should accept empty quotes", "''", "", 0},
		{"should keep yes", "yes", "yes", 0},
		{"should keep a fraction with an unsigned exponent", ".5e3", ".5e3", 0},
		{"should keep a leading underscore", "_1", "_1", 0},
		{"should keep a quoted boolean", "'true'", "true", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openValue(t, tc.value)

			got, ok := reader.RequiredStrictText("x")

			if got != tc.want || ok != (tc.problem == 0) {
				t.Errorf("RequiredStrictText = %q, %t, want %q, %t", got, ok, tc.want, tc.problem == 0)
			}

			err := reader.Err()

			checkFieldProblem(t, err, tc.problem)
		})
	}
}

func TestShouldAllowNullDates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value string
		want        *string
		problem     config.Kind
	}{
		{"should allow absence", "", nil, 0},
		{"should allow null", "null", nil, 0},
		{"should allow tagged null", "!!null x", nil, 0},
		{"should keep a month", "2026-01", new("2026-01"), 0},
		{"should reject a number", "12", nil, config.NotText},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openValue(t, tc.value)

			got := reader.StrictText("x")

			if tc.want == nil {
				if got != nil {
					t.Errorf("StrictText = %q, want nil", *got)
				}
			} else if got == nil || *got != *tc.want {
				t.Errorf("StrictText(%q) should return %q", tc.value, *tc.want)
			}

			err := reader.Err()

			checkFieldProblem(t, err, tc.problem)
		})
	}
}

func TestShouldLocateBadListItems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value string
		want        []string
		problems    []config.Problem
	}{
		{"should keep original positions", "[Go, 1, null, '2']", []string{"Go", "2"}, []config.Problem{{Location: "x.1", Kind: config.NotText}, {Location: "x.2", Kind: config.NotText}}},
		{"should reject null", "null", nil, []config.Problem{{Location: "x", Kind: config.NotList}}},
		{"should allow absence", "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openValue(t, tc.value)

			got := reader.StrictTexts("x")

			if !slices.Equal(got, tc.want) {
				t.Errorf("StrictTexts = %q, want %q", got, tc.want)
			}

			err := reader.Err()

			if len(tc.problems) > 0 {
				wantProblems(t, err, tc.problems...)
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestShouldPreferFirstDottedValue(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "x.0: first\nx: [2]", "x")

	got := reader.StrictTexts("x")

	if !slices.Equal(got, []string{"first"}) {
		t.Errorf("StrictTexts = %q, want [first]", got)
	}

	err := reader.Err()

	wantProblems(t, err, config.Problem{Location: "x.0", Kind: config.UnknownKey})
}

func TestShouldReadYearValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value string
		want        float64
		problem     config.Kind
	}{
		{"should read decimal with a leading zero", "017", 17, 0},
		{"should read binary", "0b11", 3, 0},
		{"should read octal", "0o17", 15, 0},
		{"should read hexadecimal", "0x10", 16, 0},
		{"should remove underscores", "1__0", 10, 0},
		{"should count true", "true", 1, 0},
		{"should trim quoted spaces", "' 3 '", 3, 0},
		{"should read infinity", ".inf", math.Inf(1), 0},
		{"should read NaN", ".nan", math.NaN(), 0},
		{"should require missing years", "", 0, config.Required},
		{"should reject null", "null", 0, config.NotNumber},
		{"should keep significant digits after leading zeros", strings.Repeat("0", 2_000) + "7", 7, 0},
		{"should reject a number with four hundred zeros", "1" + strings.Repeat("0", 400), 0, config.NotNumber},
		{"should reject a million digits", strings.Repeat("9", 1_000_000), 0, config.NotNumber},
		{"should reject integer overflow", strings.Repeat("9", 310), 0, config.NotNumber},
		{"should reject padded integers", "!!int ' 5'", 0, config.NotNumber},
		{"should reject padded floats", "!!float ' 5'", 0, config.NotNumber},
		{"should reject a sign after the prefix", "!!int '0x+1'", 0, config.NotNumber},
		{"should reject space after the sign", "!!float '- 5'", 0, config.NotNumber},
		{"should require binary digits", "0b_", 0, config.NotNumber},
		{"should reject quoted hexadecimal", "'0x10'", 0, config.NotNumber},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openValue(t, tc.value)
			started := time.Now()

			got, ok := reader.LenientNumber("x")

			const limit = 2 * time.Second
			if elapsed := time.Since(started); elapsed >= limit {
				t.Errorf("LenientNumber took %v, want under %v", elapsed, limit)
			}
			if ok != (tc.problem == 0) || got != tc.want && !(math.IsNaN(got) && math.IsNaN(tc.want)) {
				t.Errorf("LenientNumber = %v, %t, want %v, %t", got, ok, tc.want, tc.problem == 0)
			}

			err := reader.Err()

			checkFieldProblem(t, err, tc.problem)
		})
	}
}

func TestShouldReadFlagValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value string
		want        bool
		problem     config.Kind
	}{
		{"should read tagged yes", "!!bool YES", true, 0},
		{"should read quoted on", "'on'", true, 0},
		{"should read hexadecimal one", "0x1", true, 0},
		{"should default to false", "", false, 0},
		{"should read false", "false", false, 0},
		{"should accept underflow as zero", "1e-400", false, 0},
		{"should reject null", "null", false, config.NotBoolean},
		{"should reject padded one", "'01'", false, config.NotBoolean},
		{"should reject NaN", ".nan", false, config.NotBoolean},
		{"should reject two", "2", false, config.NotBoolean},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reader := openValue(t, tc.value)

			got := reader.LenientFlag("x")

			if got != tc.want {
				t.Errorf("LenientFlag = %t, want %t", got, tc.want)
			}

			err := reader.Err()

			checkFieldProblem(t, err, tc.problem)
		})
	}
}

func checkFieldProblem(t *testing.T, err error, kind config.Kind) {
	t.Helper()
	if kind != 0 {
		wantProblems(t, err, config.Problem{Location: "x", Kind: kind})
	} else if err != nil {
		t.Fatal(err)
	}
}
