package profiletests

import (
	"maps"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

func TestShouldSeparateEducationIDs(t *testing.T) {
	t.Parallel()
	const input = minimalProfile + `education: [{id: ed, name: n, facts: x}]
experience: [{id: job_a, name: n, facts: x}]
projects: [{id: aa, name: n, facts: x}]
`
	path := writeFile(t, "profile.yaml", input)

	candidate, err := profile.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	education := candidate.EducationIDs()

	all := candidate.EvidenceIDs()

	if !maps.Equal(education, map[string]bool{"ed": true}) || !maps.Equal(all, map[string]bool{"ed": true, "job_a": true, "aa": true}) {
		t.Errorf("education IDs = %v, all evidence IDs = %v; want ed and ed/job_a/aa", education, all)
	}
}

func TestShouldReserveNoteIDs(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]bool{"about_me": true, "doc_": true, "doc_a": true, "about_me2": false, "doc": false, "Doc_a": false} {
		name := "should allow "
		if want {
			name = "should reserve "
		}
		t.Run(name+id, func(t *testing.T) {
			t.Parallel()

			got := profile.IsReservedID(id)

			if got != want {
				t.Errorf("IsReservedID(%q) = %v, want %v", id, got, want)
			}
		})
	}
}
