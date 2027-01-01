package matching

import (
	"encoding/json/jsontext"
	"slices"

	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
)

type Requirement struct{ Text, State string }

type matchAnswer struct {
	Status, Reason           string
	Evidence, Gaps, Blockers []string
	LowCode                  bool
	RequiredYears            *float64
}

type Answer struct {
	IsProgrammingJob, RequiresMaster bool
	Label, Summary                   string
	DisplayTitle, RoleType           *string
	Technologies, Requirements       []string
	Checks                           []Requirement
	Match                            matchAnswer
}

const (
	isProgrammingJobKey = "is_programming_job"
	labelKey            = "label"
	summaryKey          = "summary"
	requiresMasterKey   = "requires_master"
	displayTitleKey     = "display_title"
	roleTypeKey         = "role_type"
	technologiesKey     = "technologies"
	requirementsKey     = "requirements"
	checksKey           = "checks"
	matchKey            = "match"
)

const (
	statusKey                  = "status"
	reasonKey                  = "reason"
	evidenceKey                = "evidence"
	gapsKey                    = "gaps"
	blockersKey                = "blockers"
	isLowCodeKey               = "is_low_code"
	requiredExperienceYearsKey = "required_experience_years"
	textKey                    = "text"
	stateKey                   = "state"
	versionKey                 = "version"
)

const (
	answerFieldCount = 10
	matchFieldCount  = 7
	checkFieldCount  = 2
)

func ReadAnswer(text string) (Answer, bool) {
	fields, ok := readDocument(text)
	if !ok || len(fields) != answerFieldCount {
		return Answer{}, false
	}
	var answer Answer
	if !answer.readRole(fields) {
		return Answer{}, false
	}
	if !answer.readDetails(fields) {
		return Answer{}, false
	}
	matchFields, ok := readObject(fields[matchKey])
	if !ok {
		return Answer{}, false
	}
	answer.Match, ok = readMatch(matchFields, fromReply)
	if !ok {
		return Answer{}, false
	}
	return answer, true
}

func (answer *Answer) readDetails(fields answerFields) bool {
	var ok bool
	answer.IsProgrammingJob, ok = readFlag(fields[isProgrammingJobKey], fromReply)
	if !ok {
		return false
	}
	answer.RequiresMaster, ok = readFlag(fields[requiresMasterKey], fromReply)
	if !ok {
		return false
	}
	answer.Summary, ok = readString(fields[summaryKey])
	if !ok {
		return false
	}
	answer.DisplayTitle, ok = optionalString(fields[displayTitleKey])
	if !ok {
		return false
	}
	answer.Technologies, ok = readStrings(fields[technologiesKey])
	if !ok {
		return false
	}
	answer.Requirements, ok = readStrings(fields[requirementsKey])
	if !ok {
		return false
	}
	answer.Checks, ok = readRequirements(fields[checksKey])
	return ok
}

func readMatch(fields answerFields, stored bool) (matchAnswer, bool) {
	var match matchAnswer
	status, ok := readStatus(fields, stored)
	if !ok {
		return matchAnswer{}, false
	}
	match.Status = status
	match.Reason, ok = readString(fields[reasonKey])
	if !ok {
		return matchAnswer{}, false
	}
	match.Evidence, ok = readStrings(fields[evidenceKey])
	if !ok {
		return matchAnswer{}, false
	}
	match.Gaps, ok = readStrings(fields[gapsKey])
	if !ok {
		return matchAnswer{}, false
	}
	match.Blockers, ok = readStrings(fields[blockersKey])
	if !ok {
		return matchAnswer{}, false
	}
	match.LowCode, ok = readFlag(fields[isLowCodeKey], stored)
	if !ok {
		return matchAnswer{}, false
	}
	match.RequiredYears, ok = readYears(fields[requiredExperienceYearsKey], stored)
	if !ok {
		return matchAnswer{}, false
	}
	return match, true
}

func readRequirements(raw jsontext.Value) ([]Requirement, bool) {
	items, ok := readArray(raw)
	if !ok {
		return nil, false
	}
	checks := make([]Requirement, len(items))
	for i, item := range items {
		fields, ok := readObject(item)
		if !ok || len(fields) != checkFieldCount {
			return nil, false
		}
		text, ok := readString(fields[textKey])
		if !ok {
			return nil, false
		}
		state, ok := readString(fields[stateKey])
		if !ok || state != "met" && state != "partly" && state != "missing" {
			return nil, false
		}
		checks[i] = Requirement{Text: text, State: state}
	}
	return checks, true
}

func (answer *Answer) readRole(fields answerFields) bool {
	var ok bool
	answer.Label, ok = readString(fields[labelKey])
	if !ok || !slices.Contains(jobroles.Levels(), answer.Label) {
		return false
	}
	answer.RoleType, ok = optionalString(fields[roleTypeKey])
	if !ok {
		return false
	}
	if role := answer.RoleType; role != nil && *role != jobroles.GeneralSoftware && !slices.Contains(jobroles.Roles(), *role) {
		return false
	}
	return true
}

func readStatus(fields answerFields, stored bool) (string, bool) {
	status, ok := readString(fields[statusKey])
	return status, ok && (stored || len(fields) == matchFieldCount && validStatus(status))
}
