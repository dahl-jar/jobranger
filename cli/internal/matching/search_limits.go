package matching

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
)

const (
	threeYears    = 3
	sixYears      = 6
	yearPrecision = 6
	cappedYears   = "The search accepts roles requiring at most {y}. A mandatory minimum above {y} is unsuitable, " +
		"even with skill fit; name the shortfall as a blocker. A master's, or a bachelor's with relevant work " +
		"experience, is unsuitable when that experience route needs more than {y} or does not state the years; name it as a blocker."
	unlimitedYears = "The search accepts roles requiring any number of years."
	juniorOnly     = "Senior and lead roles are unsuitable, even with skill fit; name the level as a blocker."
	selectedLevels = "The search accepts these levels: {names}."
	masterLimit    = "Mandatory completed master's without a bachelor/experience alternative is unsuitable; name it as a blocker."
)

var yearCaps = map[string]float64{jobroles.ZeroToOne: 1, jobroles.OneToThree: threeYears, jobroles.ThreeToSix: sixYears}

var levelNames = map[string]string{
	jobroles.Junior: "Junior", jobroles.Mid: "Mid-level", jobroles.Senior: "Senior", jobroles.Lead: "Tech lead", jobroles.NoLevel: "No level stated",
}

func MaxYears(limits config.Limits) (years float64, limited bool) {
	for _, band := range jobroles.YearBands() {
		if !slices.Contains(limits.Years, band) {
			continue
		}
		maximum, finite := yearCaps[band]
		if !finite {
			return 0, false
		}
		years = max(years, maximum)
	}
	return years, true
}

func yearBand(years float64) string {
	for _, band := range jobroles.YearBands() {
		if maximum, finite := yearCaps[band]; !finite || years <= maximum {
			return band
		}
	}
	return ""
}

func yearCount(years float64) string {
	unit := " years"
	if years == 1 {
		unit = " year"
	}
	return strconv.FormatFloat(years, 'g', yearPrecision, 64) + unit
}

func LimitText(limits config.Limits) string {
	yearLine := unlimitedYears
	if years, limited := MaxYears(limits); limited {
		yearLine = strings.ReplaceAll(cappedYears, "{y}", yearCount(years))
	}
	levelLine := juniorOnly
	if slices.Contains(limits.Levels, jobroles.Senior) || slices.Contains(limits.Levels, jobroles.Lead) {
		var names []string
		for _, level := range jobroles.Levels() {
			if slices.Contains(limits.Levels, level) {
				names = append(names, levelNames[level])
			}
		}
		levelLine = strings.ReplaceAll(selectedLevels, "{names}", strings.Join(names, ", "))
	}
	lines := []string{yearLine, levelLine}
	if limits.HideMasters {
		lines = append(lines, masterLimit)
	}
	return strings.Join(lines, "\n")
}
