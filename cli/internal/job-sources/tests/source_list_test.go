package jobsourcestests

import (
	"slices"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
)

func TestShouldKeepConfiguredOrder(t *testing.T) {
	t.Parallel()
	feeds := []config.Feed{{Kind: "teamtailor", Key: "x"}, {Kind: "ashby", Key: "y"}, {Kind: "ashby", Key: "y"}}
	all := config.Sources{Finn: true, Nav: true, LinkedIn: true, Employers: true, EmployerFeeds: feeds}
	sites := all
	sites.Employers = false
	for _, tc := range []struct {
		name     string
		settings config.Sources
		want     []string
	}{
		{"should keep repeated feeds after the sites", all, []string{"finn", "nav", "linkedin", "teamtailor:x", "ashby:y", "ashby:y"}},
		{"should skip disabled feeds", sites, []string{"finn", "nav", "linkedin"}},
		{"should read NAV alone", config.Sources{Nav: true}, []string{"nav"}},
		{"should skip every disabled source", config.Sources{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sources := jobsources.Enabled(tc.settings)

			var names []string
			for _, source := range sources {
				names = append(names, source.Name())
			}
			if !slices.Equal(names, tc.want) {
				t.Errorf("sources = %v, want %v", names, tc.want)
			}
		})
	}
}

func TestShouldImportOnlyFinnOrNAV(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source string
		imported     bool
	}{
		{"should import FINN", "finn", true},
		{"should import NAV", "nav", true},
		{"should reject uppercase NAV", "NAV", false},
		{"should skip LinkedIn", "linkedin", false},
		{"should skip employer feeds", "ashby:x", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			imported := jobsources.IsImported(tc.source)

			if imported != tc.imported {
				t.Errorf("IsImported(%q) = %t, want %t", tc.source, imported, tc.imported)
			}
		})
	}
}
