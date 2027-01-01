package matchingtests

import (
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

const (
	replyEvidence = "[\n      \"java_project\"\n    ]"
	replyReason   = "Java project demonstrates Java and Spring Boot service development."
)

func limitCandidate() matching.Candidate {
	return matching.Candidate{EvidenceIDs: map[string]bool{"job": true, "edu": true}, EducationIDs: map[string]bool{"edu": true}}
}

func classifyLimit(answer matching.Answer) (matching.Classification, bool) {
	return matching.Classify(answer, "Developer", nil, limitCandidate(), juniorLimits(), "v")
}

func TestShouldRejectInvalidMatchDetails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, old, value string }{
		{"should reject negative years", "null", "-1"},
		{"should reject years that are not a number", "null", `"NaN"`},
		{"should reject infinite years", "null", `"Infinity"`},
		{"should reject a blank reason", replyReason, `\u001c`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, replyEvidence, `["job"]`, tc.old, tc.value)
			answer, _, _ := answerInputs(t, text)

			got, ok := classifyLimit(answer)

			if ok {
				t.Errorf("Classify accepted %+v", got.Match)
			}
		})
	}
}

func TestShouldCleanBeforeCountingEvidence(t *testing.T) {
	t.Parallel()
	text := replyWith(t, replyEvidence, `[" "," job ","job","job","job","job","bad"]`, `"gaps": []`, `"gaps":[" a \u001c b "," "]`, replyReason, strings.Repeat("ø", 301))
	answer, _, _ := answerInputs(t, text)

	got, ok := classifyLimit(answer)

	want := matching.Match{Status: "stretch", Reason: strings.Repeat("ø", 299) + "…", Evidence: []string{"job", "job", "job", "job", "job"}, Gaps: []string{"a b"}, Blockers: []string{}, Version: "v"}
	if !ok || !sameMatch(&got.Match, &want) {
		t.Errorf("Classify = %+v, %t; want %+v, true", got.Match, ok, want)
	}
}

func blockedAnswerWithUnknownEvidence(t *testing.T) matching.Answer {
	t.Helper()
	text := replyWith(t, replyEvidence, `["bad"]`, `"blockers": []`, `"blockers":["x"]`)
	answer, _, _ := answerInputs(t, text)
	return answer
}

func TestShouldRejectUnknownEvidenceBeforeBlockers(t *testing.T) {
	t.Parallel()
	answer := blockedAnswerWithUnknownEvidence(t)

	got, ok := classifyLimit(answer)

	if ok {
		t.Errorf("accepted unknown evidence: %+v", got.Match)
	}
}

func TestShouldFlagUnknownEvidenceDespiteBlockers(t *testing.T) {
	t.Parallel()
	answer := blockedAnswerWithUnknownEvidence(t)

	unknown := answer.CitesUnknownEvidence(limitCandidate().EvidenceIDs, "v")

	if !unknown {
		t.Error("missed unknown evidence")
	}
}

func TestShouldRequireWorkEvidenceForReportableMatches(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, status, evidence string
		accepted               bool
	}{
		{"should reject a strong match without evidence", "strong", "[]", false},
		{"should reject a stretch match without evidence", "stretch", "[]", false},
		{"should reject a strong match with only education", "strong", `["edu"]`, false},
		{"should reject a stretch match with only education", "stretch", `["edu"]`, false},
		{"should accept a strong match with work alongside education", "strong", `["edu","job"]`, true},
		{"should accept a stretch match with work alongside education", "stretch", `["edu","job"]`, true},
		{"should accept an unknown match without evidence", "unknown", "[]", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, "strong", tc.status, replyEvidence, tc.evidence)
			answer, _, _ := answerInputs(t, text)

			got, ok := classifyLimit(answer)

			if ok != tc.accepted || ok && got.Match.Status != tc.status {
				t.Errorf("Classify = %q, %t; want status %q if accepted, accepted %t", got.Match.Status, ok, tc.status, tc.accepted)
			}
		})
	}
}

func TestShouldApplyBlockersBeforeEducation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, status, old, value string }{
		{"should mark a blocked job unsuitable", "strong", `"blockers": []`, `"blockers":["x"]`},
		{"should mark a low code job unsuitable", "strong", `"is_low_code": false`, `"is_low_code":true`},
		{"should mark excess years unsuitable", "strong", "null", "1.01"},
		{"should mark an unknown low code match unsuitable", "unknown", `"is_low_code": false`, `"is_low_code":true`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := replyWith(t, replyEvidence, `["edu"]`, "strong", tc.status, tc.old, tc.value)
			answer, _, _ := answerInputs(t, text)

			got, ok := classifyLimit(answer)

			if !ok || got.Match.Status != "unsuitable" {
				t.Errorf("Classify = %q, %t; want unsuitable, true", got.Match.Status, ok)
			}
		})
	}
}

func TestShouldKeepStrongMatchesAtTheCap(t *testing.T) {
	t.Parallel()
	text := replyWith(t, replyEvidence, `["job"]`, "null", "1")
	answer, _, _ := answerInputs(t, text)

	got, ok := classifyLimit(answer)

	if !ok || got.Match.Status != "strong" {
		t.Errorf("at cap = %q, %t; want strong, true", got.Match.Status, ok)
	}
}

func TestShouldHideStrongMatchesBetweenBands(t *testing.T) {
	t.Parallel()
	text := replyWith(t, replyEvidence, `["job"]`, "null", "2")
	answer, _, _ := answerInputs(t, text)
	limits := juniorLimits()
	limits.Years = append(limits.Years, "3-6")

	got, ok := matching.Classify(answer, "Developer", nil, limitCandidate(), limits, "v")

	if !ok || got.Match.Status != "strong" {
		t.Fatalf("between bands = %q, %t; want strong, true", got.Match.Status, ok)
	}

	ad := matching.RatedAd{IsProgrammingJob: new(true), RoleType: new("general_software"), Match: &got.Match}

	reason := ad.HiddenReason("v", config.Targets{Limits: limits})

	if reason != matching.Years {
		t.Errorf("HiddenReason = %q, want years", reason)
	}
}
