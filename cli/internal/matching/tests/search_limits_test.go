package matchingtests

import (
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func juniorLimits() config.Limits {
	return config.Limits{Levels: []string{"junior", "mid", "none"}, Years: []string{"0-1"}, HideMasters: true}
}

func TestShouldUseHighestSelectedCap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		bands   []string
		years   float64
		limited bool
	}{
		{"should cap an empty selection at zero", nil, 0, true},
		{"should cap an invalid selection at zero", []string{"bad"}, 0, true},
		{"should cap the middle band at three years", []string{"1-3"}, 3, true},
		{"should use the highest cap regardless of order", []string{"3-6", "0-1"}, 6, true},
		{"should remove the cap for an open band", []string{"6+", "0-1"}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			years, limited := matching.MaxYears(config.Limits{Years: tc.bands})

			if years != tc.years || limited != tc.limited {
				t.Errorf("MaxYears = %g, %t; want %g, %t", years, limited, tc.years, tc.limited)
			}
		})
	}
}

func TestShouldSpellOutSearchLimits(t *testing.T) {
	t.Parallel()
	const capped = "The search accepts roles requiring at most {y}. A mandatory minimum above {y} is unsuitable, even with skill fit; name the shortfall as a blocker. A master's, or a bachelor's with relevant work experience, is unsuitable when that experience route needs more than {y} or does not state the years; name it as a blocker.\nSenior and lead roles are unsuitable, even with skill fit; name the level as a blocker.\nMandatory completed master's without a bachelor/experience alternative is unsuitable; name it as a blocker."
	const unlimited = "The search accepts roles requiring any number of years.\nThe search accepts these levels: "
	six := juniorLimits()
	six.Years = append(six.Years, "3-6")
	for _, tc := range []struct {
		name   string
		limits config.Limits
		want   string
	}{
		{"should describe a one year cap", juniorLimits(), strings.ReplaceAll(capped, "{y}", "1 year")},
		{"should describe a six year cap", six, strings.ReplaceAll(capped, "{y}", "6 years")},
		{"should list every level once in order", config.Limits{Years: []string{"6+"}, Levels: []string{"none", "lead", "senior", "mid", "junior", "lead"}}, unlimited + "Junior, Mid-level, Senior, Tech lead, No level stated."},
		{"should list junior before senior", config.Limits{Years: []string{"6+"}, Levels: []string{"senior", "junior"}}, unlimited + "Junior, Senior."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := matching.LimitText(tc.limits)

			if got != tc.want {
				t.Errorf("LimitText = %q, want %q", got, tc.want)
			}
		})
	}
}
