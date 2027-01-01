package matchingtests

import (
	"encoding/json/v2"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func TestShouldReadYearsFromReplies(t *testing.T) {
	t.Parallel()
	var rows []struct {
		ID    string  `json:"id"`
		Text  string  `json:"text"`
		Years *string `json:"years"`
	}
	readFixture(t, answerGolden+"Lax/reply-years.json", &rows)
	if len(rows) != 103 {
		t.Fatalf("years cases: %d", len(rows))
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.ID] || row.ID == "" {
			t.Fatalf("invalid years ID %q", row.ID)
		}
		seen[row.ID] = true
		t.Run(row.ID, func(t *testing.T) {
			t.Parallel()
			quoted, err := json.Marshal(row.Text)
			if err != nil {
				t.Fatal(err)
			}
			text := replyWith(t, "null", string(quoted))

			answer, ok := matching.ReadAnswer(text)

			if row.Years == nil {
				if ok {
					t.Fatalf("accepted %q", row.Text)
				}
				return
			}
			years := answer.Match.RequiredYears
			if !ok || years == nil {
				t.Fatalf("rejected %q", row.Text)
			}
			if !sameYears(*years, *row.Years) {
				t.Fatalf("years %g, want %s", *years, *row.Years)
			}
		})
	}
}

func sameYears(years float64, want string) bool {
	switch want {
	case "nan":
		return math.IsNaN(years)
	case "inf":
		return math.IsInf(years, 1)
	case "-inf":
		return math.IsInf(years, -1)
	}
	number, err := strconv.ParseFloat(want, 64)
	return err == nil && math.Float64bits(years) == math.Float64bits(number)
}

func TestShouldRejectMalformedReplies(t *testing.T) {
	t.Parallel()
	const check = `{"text":"a","state":"met"},`
	const summary = `"summary": "` + originalSummary + `"`
	text := replyWith(t)
	for name, input := range map[string]string{
		"should reject an empty reply":                       "",
		"should reject a byte order mark":                    "\ufeff" + text,
		"should reject a second object":                      text + "{}",
		"should reject a comment":                            "//\n" + text,
		"should reject a trailing comma":                     replyWith(t, "null", "null,"),
		"should reject an array":                             "[]",
		"should reject an extra field":                       replyWith(t, "{", `{"x":0,`),
		"should reject a missing summary":                    replyWith(t, summary+",", ""),
		"should reject a capitalized label key":              replyWith(t, `"label"`, `"Label"`),
		"should reject an invalid label":                     replyWith(t, "none", "error"),
		"should reject an invalid role":                      replyWith(t, "backend", "other"),
		"should reject a numeric title":                      replyWith(t, `"Backend Developer"`, "4"),
		"should reject a null summary":                       replyWith(t, summary, `"summary": null`),
		"should reject null technologies":                    replyWith(t, "[\n    \"Java\",\n    \"Spring Boot\"\n  ]", "null"),
		"should reject a numeric requirement":                replyWith(t, `"Bachelor's degree"`, "1"),
		"should reject null checks":                          replyWith(t, ",\n  \"match\"", `, "checks":null, "match"`),
		"should reject an invalid sixth check":               replyWith(t, `"checks": [`, `"checks": [`+strings.Repeat(check, 5), "met\"\n    }", "bad\"\n    }"),
		"should reject an extra check field":                 replyWith(t, `"text":`, `"x":0,"text":`),
		"should reject missing check text":                   replyWith(t, `"text": "Java and Spring Boot services",`, ""),
		"should reject an extra match field":                 replyWith(t, `"match": {`, `"match": {"x":0,`),
		"should reject an invalid status":                    replyWith(t, "strong", "bad"),
		"should reject a null reason":                        replyWith(t, `"Java project demonstrates Java and Spring Boot service development."`, "null"),
		"should reject null evidence":                        replyWith(t, `"java_project"`, "null"),
		"should reject missing years":                        replyWith(t, ",\n    \"required_experience_years\": null", ""),
		"should reject an object for years":                  replyWith(t, "null", "{}"),
		"should reject two as a flag":                        replyWith(t, "true", "2"),
		"should reject a flag with leading space":            replyWith(t, "true", `" yes"`),
		"should reject an unpaired surrogate in the summary": replyWith(t, originalSummary, `\uD800`),
		"should reject invalid utf8":                         replyWith(t, "{", "{\"summary\":\"\xff\","),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, ok := matching.ReadAnswer(input)

			if ok {
				t.Fatal("accepted malformed reply")
			}
		})
	}
}

func TestShouldKeepLastAnswerValue(t *testing.T) {
	t.Parallel()
	const broken = `"summ\u0061ry":"\uD800"`
	for name, row := range map[string]struct {
		text  string
		valid bool
	}{
		"should use the valid last summary":     {replyWith(t, "{", "{"+broken+","), true},
		"should reject an invalid last summary": {replyWith(t, `"requires_master"`, broken+`,"requires_master"`), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			answer, ok := matching.ReadAnswer(row.text)

			if ok != row.valid || ok && answer.Summary != originalSummary {
				t.Fatalf("summary %q, accepted %t", answer.Summary, ok)
			}
		})
	}
}

func TestShouldReadFlexibleFlags(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{"true": "1", "false": "0", "-0.0": "-0", "1e400": "inf"} {
		t.Run("should read "+input+" as "+want+" years", func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, "true", `"YES"`, "false", "1e0", "false", `"off"`, "backend", "general_software", "null", input)

			answer, ok := matching.ReadAnswer(text)

			if !ok || !answer.IsProgrammingJob || !answer.RequiresMaster || answer.Match.LowCode || answer.RoleType == nil || *answer.RoleType != "general_software" || answer.Match.RequiredYears == nil || !sameYears(*answer.Match.RequiredYears, want) {
				t.Fatalf("unexpected answer %+v", answer)
			}
		})
	}
}

func TestShouldCountOnlyUnknownEvidence(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		ids    []string
		reason string
		want   bool
	}{
		"should flag an unknown id":                  {[]string{"x"}, "ok", true},
		"should ignore an unknown sixth id":          {[]string{"java_project", "java_project", "java_project", "java_project", "java_project", "x"}, "ok", false},
		"should ignore evidence with a blank reason": {[]string{"x"}, " ", false},
		"should ignore an empty answer":              {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var answer matching.Answer
			if row.ids != nil {
				answer.Match.Status = "strong"
				answer.Match.Evidence = row.ids
				answer.Match.Reason = row.reason
			}

			got := answer.CitesUnknownEvidence(map[string]bool{"java_project": true}, answerVersion)

			if got != row.want {
				t.Fatalf("unknown evidence: %t", got)
			}
		})
	}
}
