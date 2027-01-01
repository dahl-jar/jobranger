package matching

import (
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const (
	ashbyPrefix      = "ashby:"
	teamtailorPrefix = "teamtailor:"
)

func Preferred(group []RatedAd, version string) RatedAd {
	if len(group) == 0 {
		return RatedAd{}
	}
	selected, classified, content := group[0], group[0], group[0]
	for _, next := range group[1:] {
		if betterSource(next, selected) {
			selected = next
		}
		if betterClassification(next, classified, version) {
			classified = next
		}
		if next.descriptionLength() > content.descriptionLength() {
			content = next
		}
	}
	selected.Description = content.Description
	selected.takeClassification(classified)
	selected.mergeDetails(group)
	return selected
}

func betterSource(next, best RatedAd) bool {
	if next.direct() != best.direct() {
		return next.direct()
	}
	return next.descriptionLength() > best.descriptionLength()
}

func (ad RatedAd) direct() bool {
	return strings.HasPrefix(ad.Source, ashbyPrefix) || strings.HasPrefix(ad.Source, teamtailorPrefix)
}

func (ad RatedAd) descriptionLength() int {
	if ad.Description == nil {
		return 0
	}
	return unicodetext.Length(*ad.Description)
}

func (ad RatedAd) blocked() bool {
	return ad.Match != nil && (ad.Match.Status == unsuitableStatus || ad.Match.hasBlockers())
}

func betterClassification(next, best RatedAd, version string) bool {
	if next.current(version) != best.current(version) {
		return next.current(version)
	}
	if next.blocked() != best.blocked() {
		return next.blocked()
	}
	nextCount := len(next.Technologies) + len(next.Requirements)
	bestCount := len(best.Technologies) + len(best.Requirements)
	if nextCount != bestCount {
		return nextCount > bestCount
	}
	if hasText(next.DisplayTitle) != hasText(best.DisplayTitle) {
		return hasText(next.DisplayTitle)
	}
	return next.descriptionLength() > best.descriptionLength()
}

func (ad *RatedAd) takeClassification(classified RatedAd) {
	ad.Summary = classified.Summary
	ad.IsProgrammingJob = classified.IsProgrammingJob
	ad.DisplayTitle = classified.DisplayTitle
	ad.RoleType = classified.RoleType
	ad.Technologies = classified.Technologies
	ad.Requirements = classified.Requirements
	ad.Match = classified.Match
	ad.Assessment = classified.Assessment
	ad.AssessmentVersion = classified.AssessmentVersion
	ad.Label = classified.Label
}

func (ad *RatedAd) mergeDetails(group []RatedAd) {
	ad.Published, ad.Deadline = nil, nil
	if !hasText(ad.ApplyURL) {
		ad.ApplyURL = nil
	}
	for _, member := range group {
		ad.RequiresMaster = ad.RequiresMaster || member.RequiresMaster
		ad.Republished = ad.Republished || member.Republished
		ad.Published = earlierDate(ad.Published, member.Published)
		ad.Deadline = earlierDate(ad.Deadline, member.Deadline)
		if member.ApplyStatus != nil && *member.ApplyStatus == ads.ExpiredStatus {
			ad.ApplyStatus = member.ApplyStatus
		}
		if ad.ApplyURL == nil && hasText(member.ApplyURL) {
			ad.ApplyURL = member.ApplyURL
		}
		ad.Label = preferredLabel(ad.Label, member.Label)
	}
}

func hasText(text *string) bool { return text != nil && *text != "" }

func earlierDate(first, second *string) *string {
	if !hasText(second) {
		if !hasText(first) {
			return nil
		}
		return first
	}
	if !hasText(first) || slices.Compare(utf16.Encode([]rune(*second)), utf16.Encode([]rune(*first))) < 0 {
		return second
	}
	return first
}

func preferredLabel(current, next *string) *string {
	if next == nil || (current != nil && *current == jobroles.Lead) {
		return current
	}
	if *next == jobroles.Lead || *next == jobroles.Senior {
		return next
	}
	return current
}
