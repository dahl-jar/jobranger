package matchingtests

import (
	"encoding/json/v2"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

const (
	originalSummary = "Build Java services. A bachelor's degree is accepted."
	answerFiles     = "../../../../messages/fixtures/cli/matching/"
	answerGolden    = "../../../../dotnet/cli/tests/Jobranger.Cli.Tests/Golden/"
	answerVersion   = "test-version"
)

type expectedAd struct {
	Label            *string  `json:"label"`
	Summary          *string  `json:"summary"`
	RequiresMaster   bool     `json:"requires_master"`
	IsProgrammingJob *bool    `json:"is_programming_job"`
	DisplayTitle     *string  `json:"display_title"`
	RoleType         *string  `json:"role_type"`
	Technologies     []string `json:"technologies"`
	Requirements     []string `json:"requirements"`
	Assessment       *string  `json:"assessment"`
}

func readFixture(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func replyWith(t *testing.T, changes ...string) string {
	t.Helper()
	data, err := os.ReadFile(answerFiles + "classification.json")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for len(changes) > 0 {
		if len(changes) < 2 || !strings.Contains(text, changes[0]) {
			t.Fatalf("invalid replacement: %q", changes)
		}
		text = strings.Replace(text, changes[0], changes[1], 1)
		changes = changes[2:]
	}
	return text
}

var loadCandidate = sync.OnceValues(func() (matching.Candidate, error) {
	user, err := profile.Load(answerFiles + "profile_user.yaml")
	if err != nil {
		return matching.Candidate{}, err
	}
	return matching.Candidate{EvidenceIDs: user.EvidenceIDs(), EducationIDs: user.EducationIDs()}, nil
})

func answerInputs(t *testing.T, text string) (matching.Answer, matching.Candidate, config.Limits) {
	t.Helper()
	answer, ok := matching.ReadAnswer(text)
	if !ok {
		t.Fatalf("invalid reply: %s", text)
	}
	candidate, err := loadCandidate()
	if err != nil {
		t.Fatal(err)
	}
	return answer, candidate, juniorLimits()
}
