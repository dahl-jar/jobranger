package profile

import (
	"regexp"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	aboutID        = "about_me"
	documentPrefix = "doc_"
)

var evidencePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,39}\z`)

type evidenceIDs struct {
	seen       map[string]bool
	duplicates []*config.Section
}

func (ids *evidenceIDs) readID(item *config.Section) string {
	id, ok := item.RequiredStrictText(idKey)
	if !ok {
		return ""
	}
	if !evidencePattern.MatchString(id) {
		item.Fail(idKey, config.NotEvidenceID)
	} else if IsReservedID(id) {
		item.Fail(idKey, config.ReservedID)
	}
	if id == "" {
		return ""
	}
	if ids.seen[id] {
		ids.duplicates = append(ids.duplicates, item)
	}
	ids.seen[id] = true
	return id
}

func IsReservedID(id string) bool {
	return id == aboutID || strings.HasPrefix(id, documentPrefix)
}

func (profile Profile) EducationIDs() map[string]bool {
	ids := make(map[string]bool, len(profile.Education))
	addIDs(ids, profile.Education)
	return ids
}

func (profile Profile) EvidenceIDs() map[string]bool {
	ids := profile.EducationIDs()
	addIDs(ids, profile.Experience)
	addIDs(ids, profile.Projects)
	return ids
}

func addIDs(ids map[string]bool, entries []Evidence) {
	for _, entry := range entries {
		ids[entry.ID] = true
	}
}
