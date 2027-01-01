package profile

import (
	"regexp"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

type Profile struct {
	Summary                         string
	ProfessionalYears               float64
	HasMaster                       bool
	Education, Experience, Projects []Evidence
	Languages, Stack                []string
}

type Evidence struct {
	ID, Name, Facts string
	Start, End      *string
}

const (
	summaryKey    = "summary"
	yearsKey      = "professional_years"
	masterKey     = "has_master"
	educationKey  = "education"
	experienceKey = "experience"
	projectsKey   = "projects"
	languagesKey  = "languages"
	stackKey      = "stack"
	idKey         = "id"
	nameKey       = "name"
	factsKey      = "facts"
	startKey      = "start"
	endKey        = "end"
)

var monthPattern = regexp.MustCompile(`^\p{Nd}{4}-\p{Nd}{2}\z`)

func Load(path string) (Profile, error) {
	root, err := config.OpenFile(path, summaryKey, yearsKey, masterKey, educationKey, experienceKey, projectsKey, languagesKey, stackKey)
	if err != nil {
		return Profile{}, err
	}
	var candidate Profile
	candidate.Summary, _ = root.RequiredStrictText(summaryKey)
	candidate.ProfessionalYears = professionalYears(root)
	ids := &evidenceIDs{seen: make(map[string]bool)}
	candidate.Education = evidenceList(root, educationKey, ids)
	candidate.Experience = evidenceList(root, experienceKey, ids)
	candidate.Projects = evidenceList(root, projectsKey, ids)
	for _, item := range ids.duplicates {
		item.Fail(idKey, config.DuplicateKey)
	}
	candidate.HasMaster = root.LenientFlag(masterKey)
	candidate.Languages = root.StrictTexts(languagesKey)
	candidate.Stack = root.StrictTexts(stackKey)
	if err := root.Err(); err != nil {
		return Profile{}, err
	}
	return candidate, nil
}

func professionalYears(section *config.Section) float64 {
	years, ok := section.LenientNumber(yearsKey)
	if !ok {
		return 0
	}
	if !(years >= 0) {
		section.Fail(yearsKey, config.BelowZero)
	}
	return years
}

func evidenceList(section *config.Section, key string, ids *evidenceIDs) []Evidence {
	var entries []Evidence
	for _, item := range section.Sections(key, idKey, nameKey, factsKey, startKey, endKey) {
		entries = append(entries, readEvidence(item, ids))
	}
	return entries
}

func readEvidence(item *config.Section, ids *evidenceIDs) Evidence {
	var entry Evidence
	entry.ID = ids.readID(item)
	entry.Facts, _ = item.RequiredStrictText(factsKey)
	fieldLength(item, factsKey, entry.Facts, factsLimit)
	entry.Name, _ = item.RequiredStrictText(nameKey)
	entry.Start = month(item, startKey)
	entry.End = month(item, endKey)
	return entry
}

func month(item *config.Section, key string) *string {
	value := item.StrictText(key)
	if value == nil {
		return nil
	}
	if !monthPattern.MatchString(*value) || strings.ContainsFunc(*value, func(digit rune) bool { return digit > '\uffff' }) {
		item.Fail(key, config.NotMonth)
	}
	return value
}
