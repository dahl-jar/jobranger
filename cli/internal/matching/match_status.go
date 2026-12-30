package matching

import (
	"math"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const (
	itemLimit        = 5
	textLimit        = 300
	strongStatus     = "strong"
	stretchStatus    = "stretch"
	unsuitableStatus = "unsuitable"
	unknownStatus    = "unknown"
)

func parseMatch(answer matchAnswer, version string) (Match, bool) {
	if years := answer.RequiredYears; years != nil && (*years < 0 || math.IsNaN(*years) || math.IsInf(*years, 0)) {
		return Match{}, false
	}
	if !validStatus(answer.Status) {
		return Match{}, false
	}
	if unicodetext.TrimSpace(answer.Reason) == "" {
		return Match{}, false
	}
	return Match{
		Status: answer.Status, Reason: cleanText(answer.Reason),
		Evidence: matchItems(answer.Evidence), Gaps: matchItems(answer.Gaps), Blockers: matchItems(answer.Blockers),
		LowCode: answer.LowCode, RequiredYears: answer.RequiredYears, Version: version,
	}, true
}

func cleanText(text string) string {
	return unicodetext.CutAtWord(unicodetext.CollapseSpace(text), textLimit)
}

func matchItems(items []string) []string {
	return listedItems(items, itemLimit, textLimit, unicodetext.CollapseSpace)
}

func reportable(status string) bool {
	return status == strongStatus || status == stretchStatus
}

func finalStatus(match Match, candidate Candidate, limits config.Limits) (Match, bool) {
	hasWork, known := candidate.workEvidence(match.Evidence)
	if !known {
		return Match{}, false
	}
	years, limited := MaxYears(limits)
	exceedsLimit := limited && match.RequiredYears != nil && *match.RequiredYears > years
	if match.hasBlockers() || exceedsLimit {
		match.Status = unsuitableStatus
		return match, true
	}
	if reportable(match.Status) && !hasWork {
		return Match{}, false
	}
	if match.Status == strongStatus && len(match.Gaps) > 0 {
		match.Status = stretchStatus
	}
	return match, true
}

func validStatus(status string) bool {
	return reportable(status) || status == unsuitableStatus || status == unknownStatus
}

func (candidate Candidate) workEvidence(ids []string) (bool, bool) {
	hasWork := false
	for _, id := range ids {
		if !candidate.EvidenceIDs[id] {
			return false, false
		}
		if !candidate.EducationIDs[id] {
			hasWork = true
		}
	}
	return hasWork, true
}

func (match Match) hasBlockers() bool {
	return len(match.Blockers) > 0 || match.LowCode
}
