package matchingtests

import (
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func TestShouldReadDegreeDemands(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, summary string
		required      bool
		status        string
	}{
		{"should require a computing master’s degree", "Build services. Requires a master’s degree in computer science.", true, "unsuitable"},
		{"should require a relevant master’s degree", "Build services with a relevant master's degree.", true, "unsuitable"},
		{"should accept a bachelor’s degree instead", "Build services. Requires a master's degree or a bachelor's degree.", false, "strong"},
		{"should require a master’s after a semicolon", "Bachelor optional; requires master’s degree", true, "unsuitable"},
		{"should accept an equivalent qualification", "Must have master's degree or equivalent", false, "strong"},
		{"should require a master’s within 100 units", "Requires " + strings.Repeat("\U0001F600", 49) + " master's degree", true, "unsuitable"},
		{"should ignore a master’s beyond 100 units", "Requires " + strings.Repeat("\U0001F600", 50) + " master's degree", false, "strong"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			answer := requireYearsAnswer(t, originalSummary, tc.summary)
			candidate, limits := yearsCandidate(), yearsLimits("0-1")

			got, ok := matching.Classify(answer, "Developer", nil, candidate, limits, yearsVersion)

			if !ok {
				t.Fatal("classification rejected")
			}
			if got.RequiresMaster != tc.required || got.Match.Status != tc.status {
				t.Fatalf("degree = %t, status = %q; want %t, %q", got.RequiresMaster, got.Match.Status, tc.required, tc.status)
			}
		})
	}
}
