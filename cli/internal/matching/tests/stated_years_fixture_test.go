package matchingtests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

const yearsVersion = "v"

func requireYearsAnswer(t *testing.T, changes ...string) matching.Answer {
	t.Helper()
	pairs := []string{`"label": "none"`, `"label": "mid"`, "Java project demonstrates Java and Spring Boot service development.", "fit"}
	reply := replyWith(t, append(pairs, changes...)...)
	answer, ok := matching.ReadAnswer(reply)
	if !ok {
		t.Fatal("years reply rejected")
	}
	return answer
}

func yearsLimits(bands ...string) config.Limits {
	return config.Limits{Levels: []string{"mid"}, Years: bands}
}

func yearsCandidate() matching.Candidate {
	return matching.Candidate{EvidenceIDs: map[string]bool{"java_project": true}, EducationIDs: map[string]bool{}}
}
