package matching

import (
	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobtitles "github.com/dahl-jar/jobranger/cli/internal/job-titles"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

type Candidate struct{ EvidenceIDs, EducationIDs map[string]bool }

type Classification struct {
	ads.Classification
	Match  Match
	Checks []Requirement
}

const (
	summaryLimit      = 700
	displayTitleLimit = 80
	technologyLimit   = 5
	technologyLength  = 60
	requirementLimit  = 3
	requirementLength = 160
	assessmentLimit   = 5
)

func Classify(answer Answer, title string, description *string, candidate Candidate, limits config.Limits, version string) (Classification, bool) {
	match, ok := parseMatch(answer.Match, version)
	if !ok {
		return Classification{}, false
	}
	match, ok = finalStatus(match, candidate, limits)
	if !ok {
		return Classification{}, false
	}
	match = applyStatedYears(match, title, description, limits)
	displayTitle, role, ok := roleFields(answer)
	if !ok {
		return Classification{}, false
	}
	head := unicodetext.Head(answer.Summary, summaryLimit)
	requiresMaster := answer.RequiresMaster || (head != "" && demandsMaster(head))
	if requiresMaster {
		match.Status = unsuitableStatus
	}
	checks := assessedItems(answer.Checks)
	fields := ads.Classification{
		Label:            answer.Label,
		IsProgrammingJob: answer.IsProgrammingJob,
		RequiresMaster:   requiresMaster,
		DisplayTitle:     displayTitle,
		RoleType:         role,
		Technologies:     listedItems(answer.Technologies, technologyLimit, technologyLength, unicodetext.TrimSpace),
		Requirements:     listedItems(answer.Requirements, requirementLimit, requirementLength, unicodetext.TrimSpace),
		Assessment:       new(FormatMatch(match, checks)),
	}
	if head != "" {
		fields.Summary = &head
	}
	classification := Classification{Classification: fields, Match: match, Checks: checks}
	return WithTitleLevel(title, classification), true
}

func (answer Answer) CitesUnknownEvidence(evidence map[string]bool, version string) bool {
	match, ok := parseMatch(answer.Match, version)
	if !ok {
		return false
	}
	for _, id := range match.Evidence {
		if !evidence[id] {
			return true
		}
	}
	return false
}

func roleFields(answer Answer) (title, role *string, ok bool) {
	if !answer.IsProgrammingJob {
		return nil, nil, true
	}
	if answer.DisplayTitle == nil || answer.RoleType == nil {
		return nil, nil, false
	}
	trimmed := unicodetext.TrimSpace(*answer.DisplayTitle)
	if trimmed == "" {
		return nil, nil, false
	}
	return new(unicodetext.Head(trimmed, displayTitleLimit)), new(*answer.RoleType), true
}

func listedItems(items []string, limit, length int, normalize func(string) string) []string {
	result := make([]string, 0, min(len(items), limit))
	for _, item := range items {
		text := normalize(item)
		if text == "" {
			continue
		}
		result = append(result, unicodetext.CutAtWord(text, length))
		if len(result) == limit {
			break
		}
	}
	return result
}

func assessedItems(items []Requirement) []Requirement {
	items = items[:min(len(items), assessmentLimit)]
	checks := make([]Requirement, 0, len(items))
	for _, item := range items {
		text := unicodetext.TrimSpace(item.Text)
		if text != "" {
			checks = append(checks, Requirement{Text: unicodetext.CutAtWord(text, requirementLength), State: item.State})
		}
	}
	return checks
}

func WithTitleLevel(title string, classification Classification) Classification {
	if level, ok := jobtitles.Level(title); ok {
		classification.Label = level
	}
	return classification
}
