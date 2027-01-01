package profile

import (
	"math"
	"strconv"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const nullValue = "null"

func (profile Profile) Text() string {
	target := appendKey([]byte{'{'}, rootDepth, summaryKey, true)
	target = jsonvalues.AppendString(target, profile.Summary)
	target = appendKey(target, rootDepth, yearsKey, false)
	if math.IsInf(profile.ProfessionalYears, 0) || math.IsNaN(profile.ProfessionalYears) {
		target = append(target, nullValue...)
	} else {
		target = jsonvalues.AppendNumber(target, profile.ProfessionalYears)
	}
	target = appendKey(target, rootDepth, masterKey, false)
	target = strconv.AppendBool(target, profile.HasMaster)
	target = appendKey(target, rootDepth, educationKey, false)
	target = appendItems(target, profile.Education, appendEvidence)
	target = appendKey(target, rootDepth, experienceKey, false)
	target = appendItems(target, profile.Experience, appendEvidence)
	target = appendKey(target, rootDepth, projectsKey, false)
	target = appendItems(target, profile.Projects, appendEvidence)
	target = appendKey(target, rootDepth, languagesKey, false)
	target = appendItems(target, profile.Languages, jsonvalues.AppendString)
	target = appendKey(target, rootDepth, stackKey, false)
	target = appendItems(target, profile.Stack, jsonvalues.AppendString)
	return string(append(appendLine(target, 0), '}'))
}

func appendEvidence(target []byte, entry Evidence) []byte {
	target = appendKey(append(target, '{'), fieldDepth, idKey, true)
	target = jsonvalues.AppendString(target, entry.ID)
	target = appendKey(target, fieldDepth, nameKey, false)
	target = jsonvalues.AppendString(target, entry.Name)
	target = appendKey(target, fieldDepth, factsKey, false)
	target = jsonvalues.AppendString(target, entry.Facts)
	target = appendKey(target, fieldDepth, startKey, false)
	target = appendMonth(target, entry.Start)
	target = appendKey(target, fieldDepth, endKey, false)
	target = appendMonth(target, entry.End)
	return append(appendLine(target, itemDepth), '}')
}

func appendMonth(target []byte, value *string) []byte {
	if value == nil {
		return append(target, nullValue...)
	}
	return jsonvalues.AppendString(target, *value)
}
