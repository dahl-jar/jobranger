package matchingtests

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

const (
	savedExample = `{"status": "strong", "reason": "OK", "evidence": ["a", "b"], "gaps": [], "blockers": [], "is_low_code": false, "required_experience_years": 3.0, "version": "v"`
	savedChecks  = `, "checks": [{"text": "Go", "state": "met"}]}`
)

func TestShouldIgnoreDamagedMatches(t *testing.T) {
	t.Parallel()
	for name, row := range map[string][2]string{
		"should ignore a missing assessment":             {},
		"should ignore unfinished json":                  {savedExample + savedChecks, "{"},
		"should ignore an array":                         {savedExample + savedChecks, "[]"},
		"should ignore a key with an unpaired surrogate": {`{`, `{"\uD800":7,`},
		"should ignore a missing version":                {`, "version": "v"`, ""},
		"should ignore an empty version":                 {`"v"`, `""`},
		"should ignore missing years":                    {`, "required_experience_years": 3.0`, ""},
		"should ignore quoted years":                     {"3.0", `"3"`},
		"should ignore boolean years":                    {"3.0", "true"},
		"should ignore negative years":                   {"3.0", "-1"},
		"should ignore overflowing years":                {"3.0", "1e400"},
		"should ignore a numeric low code flag":          {"false", "1"},
		"should ignore missing evidence":                 {`"evidence": ["a", "b"], `, ""},
		"should ignore a boolean gap":                    {"[]", "[false]"},
		"should ignore null blockers":                    {`"blockers": []`, `"blockers": null`},
		"should ignore a blank reason":                   {"OK", " "},
		"should ignore an invalid status":                {"strong", "bad"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ad := ads.Ad{ID: "a"}
			if row[0] != "" {
				text := strings.Replace(savedExample+savedChecks, row[0], row[1], 1)
				if text == savedExample+savedChecks {
					t.Fatal("missing damage")
				}
				ad.Assessment = &text
			}

			rated := matching.Rate(ad)

			if rated.ID != "a" || rated.Match != nil {
				t.Fatalf("damaged row: %+v", rated)
			}
		})
	}
}

func TestShouldReadStoredEvidenceWithoutProfile(t *testing.T) {
	t.Parallel()
	text := strings.NewReplacer("strong", "unknown", "OK", " a  b ", `"v"`, `" "`).Replace(savedExample) + `, "checks":7,"extra":"\uD800"}`

	rated := matching.Rate(ads.Ad{Assessment: &text, AssessmentVersion: new("old")})

	match := rated.Match
	if match == nil || match.Version != " " || match.Status != "unknown" || match.Reason != "a b" || !slices.Equal(match.Evidence, []string{"a", "b"}) || match.RequiredYears == nil || *match.RequiredYears != 3 {
		t.Fatalf("saved evidence: %+v", match)
	}
}

func TestShouldLimitSavedNesting(t *testing.T) {
	t.Parallel()
	for name, depth := range map[string]int{
		"should accept depth 64": 63,
		"should reject depth 65": 64,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := savedExample + `, "extra":` + strings.Repeat("[", depth) + "null" + strings.Repeat("]", depth) + savedChecks

			match := matching.ParseMatch(&text)

			if depth == 64 {
				if match != nil {
					t.Fatalf("accepted depth 65: %+v", match)
				}
				return
			}
			if match == nil {
				t.Fatal("rejected depth 64")
			}

			rewritten := matching.FormatMatch(*match, nil)

			if rewritten != savedExample+"}" {
				t.Fatalf("depth 64: %+v", match)
			}
		})
	}
}

func TestShouldPreserveSavedNumberSpelling(t *testing.T) {
	t.Parallel()
	match := matching.Match{Status: "strong", Reason: "OK", Evidence: []string{"a", "b"}, RequiredYears: new(math.Copysign(0, -1)), Version: "v"}
	want := strings.Replace(savedExample, "3.0", "-0.0", 1) + "}"

	got := matching.FormatMatch(match, nil)

	if got != want {
		t.Fatalf("saved %s, want %s", got, want)
	}
}
