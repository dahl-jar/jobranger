package matching

import (
	"strconv"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const listSeparator = ", "

type Match struct {
	Status, Reason           string
	Evidence, Gaps, Blockers []string
	LowCode                  bool
	RequiredYears            *float64
	Version                  string
}

type RatedAd struct {
	ads.Ad
	Match *Match
}

func Rate(ad ads.Ad) RatedAd {
	return RatedAd{Ad: ad, Match: ParseMatch(ad.Assessment)}
}

func ParseMatch(text *string) *Match {
	if text == nil {
		return nil
	}
	fields, ok := readDocument(*text)
	if !ok {
		return nil
	}
	version, ok := readString(fields[versionKey])
	if !ok || version == "" {
		return nil
	}
	answer, ok := readMatch(fields, fromStorage)
	if !ok {
		return nil
	}
	match, ok := parseMatch(answer, version)
	if !ok {
		return nil
	}
	return &match
}

func FormatMatch(match Match, checks []Requirement) string {
	target := jsonvalues.AppendString([]byte(`{"`+statusKey+`": `), match.Status)
	target = jsonvalues.AppendString(append(target, `, "`+reasonKey+`": `...), match.Reason)
	target = jsonvalues.AppendStrings(append(target, `, "`+evidenceKey+`": `...), match.Evidence, listSeparator)
	target = jsonvalues.AppendStrings(append(target, `, "`+gapsKey+`": `...), match.Gaps, listSeparator)
	target = jsonvalues.AppendStrings(append(target, `, "`+blockersKey+`": `...), match.Blockers, listSeparator)
	target = strconv.AppendBool(append(target, `, "`+isLowCodeKey+`": `...), match.LowCode)
	target = append(target, `, "`+requiredExperienceYearsKey+`": `...)
	if match.RequiredYears == nil {
		target = append(target, "null"...)
	} else {
		target = jsonvalues.AppendNumber(target, *match.RequiredYears)
	}
	target = jsonvalues.AppendString(append(target, `, "`+versionKey+`": `...), match.Version)
	target = appendRequirements(target, checks)
	return string(append(target, '}'))
}

func appendRequirements(target []byte, checks []Requirement) []byte {
	if len(checks) == 0 {
		return target
	}
	target = append(target, `, "`+checksKey+`": [`...)
	for i, check := range checks {
		if i > 0 {
			target = append(target, listSeparator...)
		}
		target = jsonvalues.AppendString(append(target, `{"`+textKey+`": `...), check.Text)
		target = jsonvalues.AppendString(append(target, `, "`+stateKey+`": `...), check.State)
		target = append(target, '}')
	}
	return append(target, ']')
}
