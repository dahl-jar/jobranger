package profiletests

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

func TestShouldIncludeNoteEvidence(t *testing.T) {
	t.Parallel()
	path := writeFile(t, notesFile, "about: Student\n"+singleDocument)

	notes, err := profile.LoadNotes(path)
	if err != nil {
		t.Fatal(err)
	}
	candidate := profile.Profile{Experience: []profile.Evidence{{ID: "job_a"}}}

	ids, err := profile.CandidateEvidence(candidate, notes, path)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(ids, map[string]bool{"job_a": true, "about_me": true, "doc_a": true}) {
		t.Errorf("candidate IDs = %v, want job_a, about_me and doc_a", ids)
	}
}

func TestShouldIncludeNoteIDs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, input string
		want        map[string]bool
	}{
		{"should include document ids", "about: Student\n" + singleDocument, map[string]bool{"about_me": true, "doc_a": true}},
		{"should keep blank about evidence", "about: ' '", map[string]bool{"about_me": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			notes := loadNotes(t, tc.input)

			got := notes.IDs()

			if !maps.Equal(got, tc.want) {
				t.Errorf("note IDs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShouldSortEvidenceClashes(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), notesFile)
	candidate := profile.Profile{Experience: []profile.Evidence{{ID: "doc_b"}, {ID: "doc_a"}}}
	notes := profile.Notes{Documents: []profile.Document{{ID: "doc_b"}, {ID: "doc_a"}}}

	ids, err := profile.CandidateEvidence(candidate, notes, path)

	checkCandidateProblems(t, err, config.Problem{Location: "doc_a", Kind: config.DuplicateKey}, config.Problem{Location: "doc_b", Kind: config.DuplicateKey})
	if ids != nil || err.Error() != path+": invalid config" {
		t.Errorf("clashes = %v, %v, want nil and error at %s", ids, err, path)
	}
}
