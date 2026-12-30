package profiletests

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

type profileRow struct {
	ID     string         `json:"id"`
	Field  string         `json:"field"`
	YAML   string         `json:"yaml"`
	Expect profileOutcome `json:"expect"`
}
type profileOutcome struct {
	Value  json.RawMessage `json:"value"`
	Errors []profileFault  `json:"errors"`
	Crash  string          `json:"crash"`
}
type profileFault struct {
	Loc  string `json:"loc"`
	Type string `json:"type"`
}

func readProfileRows(t *testing.T) []profileRow {
	t.Helper()
	data, err := os.ReadFile(profileRowsPath)
	if err != nil {
		t.Fatal(err)
	}
	var rows []profileRow
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func profileProblems(faults []profileFault) []string {
	kinds := map[string]string{
		"bool_type": "NotBoolean", "bool_parsing": "NotBoolean",
		"float_type": "NotNumber", "float_parsing": "NotNumber",
		"greater_than_equal": "BelowZero", "missing": "Required", "extra_forbidden": "UnknownKey",
		"tuple_type": "NotList", "model_type": "NotSection", "string_type": "NotText",
	}
	var problems []string
	for _, fault := range faults {
		location := fault.Loc
		if location == "" {
			location = "profile.yaml"
		}
		kind := kinds[fault.Type]
		if fault.Type == "string_pattern_mismatch" {
			kind = "NotMonth"
			if strings.HasSuffix(location, ".id") {
				kind = "NotEvidenceID"
			}
		}
		if kind == "" {
			kind = "unknown reference error: " + fault.Type
		}
		problems = append(problems, location+" "+kind)
	}
	slices.Sort(problems)
	return problems
}

func profileValue(candidate profile.Profile, field string) (any, error) {
	switch field {
	case "document":
		return candidate, nil
	case "summary":
		return candidate.Summary, nil
	case "professional_years":
		return candidate.ProfessionalYears, nil
	case "has_master":
		return candidate.HasMaster, nil
	case "languages":
		return candidate.Languages, nil
	case "stack":
		return candidate.Stack, nil
	}
	return projectValue(candidate.Projects, field)
}

func projectValue(projects []profile.Evidence, field string) (any, error) {
	if len(projects) != 1 {
		return nil, fmt.Errorf("%s: got %d projects, want one", field, len(projects))
	}
	entry := projects[0]
	switch field {
	case "evidence.id":
		return entry.ID, nil
	case "evidence.name":
		return entry.Name, nil
	case "evidence.facts":
		return entry.Facts, nil
	case "evidence.start":
		return entry.Start, nil
	case "evidence.end":
		return entry.End, nil
	}
	return nil, fmt.Errorf("unknown profile field %q", field)
}

func expectedProfileValue(row profileRow) (any, error) {
	switch row.ID {
	case `summary 'a\tb'`:
		return "a\tb", nil
	case `summary 'a\t'`, `summary "'a'\t"`:
		return "a", nil
	case `summary '|\t\n  a'`:
		return "a\n", nil
	case `summary 'a#b\t'`:
		return "a#b", nil
	case `professional_years '3\t'`, `professional_years '\t3'`:
		return float64(3), nil
	case `document 'professional_years: 1\nsummary: |\t'`:
		return documentValue(row.YAML)
	}
	return recordedValue(row)
}

func recordedValue(row profileRow) (any, error) {
	value := row.Expect.Value
	switch row.Field {
	case "document":
		if string(value) != "null" {
			return nil, fmt.Errorf("unexpected document value %s", value)
		}
		return documentValue(row.YAML)
	case "professional_years":
		var years string
		if err := json.Unmarshal(value, &years); err != nil {
			return nil, err
		}
		return strconv.ParseFloat(years, 64)
	case "languages", "stack":
		var list []string
		err := json.Unmarshal(value, &list)
		return list, err
	case "evidence.start", "evidence.end":
		var month *string
		err := json.Unmarshal(value, &month)
		return month, err
	case "has_master", "summary", "evidence.id", "evidence.name", "evidence.facts":
		var result any
		err := json.Unmarshal(value, &result)
		return result, err
	}
	return nil, fmt.Errorf("unknown field %q", row.Field)
}

func documentValue(text string) (profile.Profile, error) {
	candidate := profile.Profile{Summary: "s", ProfessionalYears: 1}
	switch text {
	case minimalProfile + "languages: [a, a]\n":
		candidate.Languages = []string{"a", "a"}
	case minimalProfile + "projects:\n  - id: abc\n    name: n\n    facts: x\n    start: 2025-01\n    end: 2024-01\n":
		candidate.Projects = []profile.Evidence{{ID: "abc", Name: "n", Facts: "x", Start: new("2025-01"), End: new("2024-01")}}
	case minimalProfile + "stack: []\n":
	case "professional_years: 1\nsummary: |\t":
		candidate.Summary = ""
	default:
		return profile.Profile{}, fmt.Errorf("unknown document %q", text)
	}
	return candidate, nil
}

func sameProfileValue(got, want any) bool {
	switch expected := want.(type) {
	case float64:
		years, ok := got.(float64)
		return ok && math.Float64bits(years) == math.Float64bits(expected)
	case []string:
		items, ok := got.([]string)
		return ok && slices.Equal(items, expected)
	case *string:
		month, ok := got.(*string)
		return ok && sameMonth(month, expected)
	case profile.Profile:
		candidate, ok := got.(profile.Profile)
		return ok && sameProfile(candidate, expected)
	default:
		return got == want
	}
}

func sameEvidence(left, right profile.Evidence) bool {
	return left.ID == right.ID && left.Name == right.Name && left.Facts == right.Facts &&
		sameProfileValue(left.Start, right.Start) && sameProfileValue(left.End, right.End)
}

func sameMonth(month, expected *string) bool {
	return month == expected || month != nil && expected != nil && *month == *expected
}

func sameProfile(candidate, expected profile.Profile) bool {
	return candidate.Summary == expected.Summary && candidate.HasMaster == expected.HasMaster &&
		sameProfileValue(candidate.ProfessionalYears, expected.ProfessionalYears) &&
		slices.Equal(candidate.Languages, expected.Languages) && slices.Equal(candidate.Stack, expected.Stack) &&
		slices.EqualFunc(candidate.Education, expected.Education, sameEvidence) &&
		slices.EqualFunc(candidate.Experience, expected.Experience, sameEvidence) &&
		slices.EqualFunc(candidate.Projects, expected.Projects, sameEvidence)
}
