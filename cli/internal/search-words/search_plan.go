package searchwords

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
	jobtitles "github.com/dahl-jar/jobranger/cli/internal/job-titles"
)

//go:embed role_words.json
var roleWords string

type entry struct {
	LinkedInKeywords []string    `json:"linkedin_keywords"`
	NAVOccupations   []string    `json:"nav_styrk"`
	FinnOccupations  []string    `json:"finn_occupations"`
	TitleWords       []string    `json:"title_words"`
	NAVCategories    [][2]string `json:"nav_categories"`
}

type catalogue struct {
	General             entry            `json:"base"`
	Roles               map[string]entry `json:"roles"`
	GenericWords        []string         `json:"generic_words"`
	RoleNouns           []string         `json:"role_nouns"`
	NonSoftwarePrefixes []string         `json:"non_software_prefixes"`
	Acronyms            []string         `json:"acronyms"`
	developer           []string
}

var words = readCatalogue()

func readCatalogue() catalogue {
	var result catalogue
	decoder := json.NewDecoder(strings.NewReader(roleWords))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		panic(fmt.Errorf("read role words: %w", err))
	}
	entries := []entry{result.General}
	for _, role := range jobroles.Roles() {
		entries = append(entries, result.Roles[role])
	}
	result.developer = union(entries, func(role entry) []string { return role.TitleWords })
	return result
}

type Plan struct {
	LinkedInKeywords, NAVOccupations, FinnOccupations []string
	SkippedLevels                                     map[string]bool
	categories                                        map[[2]string]bool
	selected                                          []string
}

func PlanFor(targets config.Targets) Plan {
	entries := []entry{words.General}
	for _, role := range targets.Subfields {
		if selected, ok := words.Roles[role]; ok {
			entries = append(entries, selected)
		}
	}
	plan := Plan{
		LinkedInKeywords: union(entries, func(role entry) []string { return role.LinkedInKeywords }),
		NAVOccupations:   union(entries, func(role entry) []string { return role.NAVOccupations }),
		FinnOccupations:  union(entries, func(role entry) []string { return role.FinnOccupations }),
		selected:         union(entries, func(role entry) []string { return role.TitleWords }),
		categories:       make(map[[2]string]bool),
		SkippedLevels:    map[string]bool{jobroles.Senior: true, jobroles.Lead: true},
	}
	for _, role := range entries {
		for _, category := range role.NAVCategories {
			plan.categories[category] = true
		}
	}
	for _, level := range targets.Limits.Levels {
		delete(plan.SkippedLevels, level)
	}
	return plan
}

func union(entries []entry, terms func(entry) []string) []string {
	var result []string
	seen := make(map[string]bool)
	for _, role := range entries {
		for _, term := range terms(role) {
			if !seen[term] {
				seen[term] = true
				result = append(result, term)
			}
		}
	}
	return result
}

func (plan Plan) IsDeveloperCategory(level1, level2 string) bool {
	return plan.categories[[2]string{strings.ToLower(strings.TrimSpace(level1)), strings.ToLower(strings.TrimSpace(level2))}]
}

func (plan Plan) SkipsTitle(title string) bool {
	level, ok := jobtitles.Level(title)
	return ok && plan.SkippedLevels[level]
}
