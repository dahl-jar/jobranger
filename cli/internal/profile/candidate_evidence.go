package profile

import (
	"fmt"
	"maps"
	"slices"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

func (notes Notes) IDs() map[string]bool {
	ids := make(map[string]bool)
	if notes.About != "" {
		ids[aboutID] = true
	}
	for _, document := range notes.Documents {
		ids[document.ID] = true
	}
	return ids
}

func CandidateEvidence(profile Profile, notes Notes, notesPath string) (map[string]bool, error) {
	ids := profile.EvidenceIDs()
	var problems []config.Problem
	for _, id := range slices.Sorted(maps.Keys(notes.IDs())) {
		if ids[id] {
			problems = append(problems, config.Problem{Location: id, Kind: config.DuplicateKey})
		}
		ids[id] = true
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s: %w", notesPath, &config.InvalidError{Problems: problems})
	}
	return ids, nil
}
