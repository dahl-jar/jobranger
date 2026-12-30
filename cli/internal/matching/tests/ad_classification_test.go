package matchingtests

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func sameValue[T comparable](left, right *T) bool {
	return left == right || left != nil && right != nil && *left == *right
}

func TestShouldClassifyEveryAd(t *testing.T) {
	t.Parallel()
	var cases []struct {
		ID          string  `json:"id"`
		Title       string  `json:"title"`
		Description *string `json:"description"`
	}
	var replies map[string]string
	var expected map[string]expectedAd
	readFixture(t, answerFiles+"matching_cases.json", &cases)
	readFixture(t, answerFiles+"matching_replies.json", &replies)
	readFixture(t, answerGolden+"Classify/classifications.json", &expected)
	if len(cases) != 34 || len(replies) != len(cases) || len(expected) != len(cases) {
		t.Fatalf("cases %d, replies %d, classifications %d", len(cases), len(replies), len(expected))
	}
	seen := map[string]bool{}
	for _, row := range cases {
		want, found := expected[row.ID]
		if !found || seen[row.ID] || row.ID == "" || replies[row.ID] == "" {
			t.Fatalf("missing or duplicate case %q", row.ID)
		}
		seen[row.ID] = true
		t.Run(row.ID, func(t *testing.T) {
			t.Parallel()
			answer, candidate, limits := answerInputs(t, replies[row.ID])

			got, ok := matching.Classify(answer, row.Title, row.Description, candidate, limits, answerVersion)

			if !ok {
				t.Fatal("classification rejected")
			}
			checkAdFields(t, got, want)
			if want.Assessment == nil {
				t.Fatal("missing reference assessment")
			}
			if !sameValue(got.Assessment, want.Assessment) {
				t.Fatalf("assessment mismatch: %+v, want %s", got.Match, *want.Assessment)
			}
			checkAssessment(t, got, *want.Assessment)
		})
	}
}

func checkAssessment(t *testing.T, got matching.Classification, text string) {
	t.Helper()
	var want expectedAssessment
	err := json.Unmarshal([]byte(text), &want)
	if err != nil {
		t.Fatal(err)
	}
	checks := make([]matching.Requirement, len(want.Checks))
	for i, check := range want.Checks {
		checks[i] = matching.Requirement{Text: check.Text, State: check.State}
	}
	if !slices.Equal(got.Checks, checks) {
		t.Fatalf("checks %+v, want %+v", got.Checks, checks)
	}

	saved := matching.ParseMatch(&text)

	if saved == nil {
		t.Fatal("could not read reference assessment")
	}
	for _, match := range []matching.Match{got.Match, *saved} {
		checkMatchFields(t, match, want)
	}

	rewritten := matching.FormatMatch(*saved, got.Checks)

	if rewritten != text {
		t.Fatalf("rewrite %s, want %s", rewritten, text)
	}
}

func TestShouldRejectIncompleteProgrammingJobs(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][2]string{
		"should reject a missing title": {`"Backend Developer"`, "null"},
		"should reject a blank title":   {`"Backend Developer"`, `"\u001c"`},
		"should reject a missing role":  {`"backend"`, "null"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, change[:]...)
			answer, candidate, limits := answerInputs(t, text)

			_, ok := matching.Classify(answer, "Developer", nil, candidate, limits, answerVersion)

			if ok {
				t.Fatal("accepted incomplete job")
			}
		})
	}
}

func TestShouldClearRoleForOtherJobs(t *testing.T) {
	t.Parallel()
	text := replyWith(t, "true", "false")
	answer, candidate, limits := answerInputs(t, text)

	got, ok := matching.Classify(answer, "Developer", nil, candidate, limits, answerVersion)

	if !ok || got.DisplayTitle != nil || got.RoleType != nil {
		t.Fatalf("other job: %+v", got)
	}
}

func TestShouldValidateBeforeApplyingAdLimits(t *testing.T) {
	t.Parallel()
	for name, description := range map[string]*string{
		"should reject education alone before the years limit":  new("Du må ha minst 3 års erfaring"),
		"should reject education alone before the degree limit": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, "java_project", "education")
			answer, candidate, limits := answerInputs(t, text)
			answer.RequiresMaster = description == nil

			_, ok := matching.Classify(answer, "Developer", description, candidate, limits, answerVersion)

			if ok {
				t.Fatal("accepted education alone")
			}
		})
	}
}

func TestShouldApplyMasterRequirementFromSummary(t *testing.T) {
	t.Parallel()
	text := replyWith(t, originalSummary, "Build services. Requires a master's degree in computer science.")
	answer, candidate, limits := answerInputs(t, text)
	limits.HideMasters = false

	got, ok := matching.Classify(answer, "Developer", nil, candidate, limits, answerVersion)

	if !ok || !got.RequiresMaster || got.Match.Status != "unsuitable" || got.Assessment == nil || !strings.Contains(*got.Assessment, `"status": "unsuitable"`) {
		t.Fatalf("master requirement: %+v", got)
	}
}

func TestShouldCutListsInOrder(t *testing.T) {
	t.Parallel()
	text := replyWith(t)
	answer, candidate, limits := answerInputs(t, text)
	answer.Technologies = []string{" ", "A", "B", "C", "D", "E", "F"}
	answer.Requirements = []string{" ", "A", "B", "C", "D"}
	answer.Checks = nil
	for _, text := range []string{" ", "A", "B", "C", "D", "E"} {
		answer.Checks = append(answer.Checks, matching.Requirement{Text: text, State: "met"})
	}

	got, ok := matching.Classify(answer, "Developer", nil, candidate, limits, answerVersion)

	want := []matching.Requirement{{Text: "A", State: "met"}, {Text: "B", State: "met"}, {Text: "C", State: "met"}, {Text: "D", State: "met"}}
	if !ok || !slices.Equal(got.Technologies, []string{"A", "B", "C", "D", "E"}) || !slices.Equal(got.Requirements, []string{"A", "B", "C"}) || !slices.Equal(got.Checks, want) {
		t.Fatalf("cut lists: %+v", got)
	}
}

func TestShouldLimitTextByCodePoint(t *testing.T) {
	t.Parallel()
	const letter = "\U00010400"
	text := replyWith(t)
	answer, candidate, limits := answerInputs(t, text)
	answer.Summary = strings.Repeat(letter, 701) + " requires a master's degree"
	answer.DisplayTitle = new(" " + strings.Repeat(letter, 81) + " ")
	long := strings.Repeat(letter, 161)
	answer.Technologies = []string{long}
	answer.Requirements = []string{long}
	answer.Checks = []matching.Requirement{{Text: long, State: "met"}}

	got, ok := matching.Classify(answer, "Developer", nil, candidate, limits, answerVersion)

	cut := strings.Repeat(letter, 159) + "…"
	if !ok || got.RequiresMaster || !sameValue(got.Summary, new(strings.Repeat(letter, 700))) || !sameValue(got.DisplayTitle, new(strings.Repeat(letter, 80))) ||
		!slices.Equal(got.Technologies, []string{strings.Repeat(letter, 59) + "…"}) || !slices.Equal(got.Requirements, []string{cut}) || !slices.Equal(got.Checks, []matching.Requirement{{Text: cut, State: "met"}}) {
		t.Fatalf("code point limits: %+v", got)
	}
}

func TestShouldKeepOnlyNonemptySummaries(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]*string{
		"should omit an empty summary":       nil,
		"should keep a space in the summary": new(" "),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t)
			answer, candidate, limits := answerInputs(t, text)
			answer.Summary = ""
			if want != nil {
				answer.Summary = " "
			}

			got, ok := matching.Classify(answer, "Developer", nil, candidate, limits, answerVersion)

			if !ok || !sameValue(got.Summary, want) {
				t.Fatalf("summary for %q: %v", answer.Summary, got.Summary)
			}
		})
	}
}

func TestShouldUseLevelFromAdTitle(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]string{"Seniorutvikler": "senior", "Senior Tech Lead": "lead", "Junior Architect": "mid"} {
		t.Run("should classify "+strings.ToLower(title)+" as "+want, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, "none", "mid")
			answer, candidate, limits := answerInputs(t, text)

			got, ok := matching.Classify(answer, title, nil, candidate, limits, answerVersion)

			if !ok || got.Label != want {
				t.Fatalf("label %q, want %q", got.Label, want)
			}
		})
	}
}

func TestShouldUpdateTheLevelWithoutChangingTheOriginal(t *testing.T) {
	t.Parallel()
	text := replyWith(t, "none", "mid")
	answer, candidate, limits := answerInputs(t, text)
	got, ok := matching.Classify(answer, "Junior Architect", nil, candidate, limits, answerVersion)
	if !ok {
		t.Fatal("classification rejected")
	}

	updated := matching.WithTitleLevel("Seniorutvikler", got)

	if updated.Label != "senior" || got.Label != "mid" {
		t.Fatalf("original %s, updated %s", got.Label, updated.Label)
	}
}

func checkAdFields(t *testing.T, got matching.Classification, want expectedAd) {
	t.Helper()
	if !sameValue(&got.Label, want.Label) || !sameValue(&got.IsProgrammingJob, want.IsProgrammingJob) || got.RequiresMaster != want.RequiresMaster ||
		!sameValue(got.Summary, want.Summary) || !sameValue(got.DisplayTitle, want.DisplayTitle) || !sameValue(got.RoleType, want.RoleType) ||
		!slices.Equal(got.Technologies, want.Technologies) || !slices.Equal(got.Requirements, want.Requirements) {
		t.Fatalf("classification %+v, want %+v", got.Classification, want)
	}
}

type expectedAssessment struct {
	Status   string   `json:"status"`
	Reason   string   `json:"reason"`
	Evidence []string `json:"evidence"`
	Gaps     []string `json:"gaps"`
	Blockers []string `json:"blockers"`
	LowCode  bool     `json:"is_low_code"`
	Years    *float64 `json:"required_experience_years"`
	Version  string   `json:"version"`
	Checks   []struct {
		Text  string `json:"text"`
		State string `json:"state"`
	} `json:"checks"`
}

func checkMatchFields(t *testing.T, match matching.Match, want expectedAssessment) {
	t.Helper()
	if match.Status != want.Status || match.Reason != want.Reason || match.Version != want.Version || match.LowCode != want.LowCode ||
		!sameValue(match.RequiredYears, want.Years) || !slices.Equal(match.Evidence, want.Evidence) || !slices.Equal(match.Gaps, want.Gaps) || !slices.Equal(match.Blockers, want.Blockers) {
		t.Fatalf("match %+v, want %+v", match, want)
	}
}
