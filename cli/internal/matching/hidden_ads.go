package matching

import (
	"slices"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
)

type HiddenReason string

const (
	Senior  HiddenReason = "senior"
	Years   HiddenReason = "years"
	Masters HiddenReason = "masters"
	Role    HiddenReason = "role"
	Place   HiddenReason = "place"
	Other   HiddenReason = "other"
)

func (ad RatedAd) HiddenReason(version string, targets config.Targets) HiddenReason {
	if ad.IsProgrammingJob == nil || !*ad.IsProgrammingJob {
		return Other
	}
	if !ad.matchesRole(targets.Subfields) {
		return Role
	}
	if reason := ad.limitReason(targets.Limits); reason != "" {
		return reason
	}
	if !targets.Relocate && !placeMatches(ad.Location, targets.Places) {
		return Place
	}
	if !ad.current(version) || !reportable(ad.Match.Status) || ad.blocked() {
		return Other
	}
	return ""
}

func (ad RatedAd) limitReason(limits config.Limits) HiddenReason {
	if ad.Label != nil {
		if level, ok := jobroles.LevelOf(*ad.Label); ok && !slices.Contains(limits.Levels, level) {
			return Senior
		}
	}
	if ad.Match != nil && ad.Match.RequiredYears != nil && !slices.Contains(limits.Years, yearBand(*ad.Match.RequiredYears)) {
		return Years
	}
	if limits.HideMasters && ad.RequiresMaster {
		return Masters
	}
	return ""
}

func (ad RatedAd) current(version string) bool { return ad.Match != nil && ad.Match.Version == version }

func (ad RatedAd) matchesRole(roles []string) bool {
	return ad.RoleType != nil && *ad.RoleType != "" && (*ad.RoleType == jobroles.GeneralSoftware || slices.Contains(roles, *ad.RoleType))
}
