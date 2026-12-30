package profiletests

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

const notesFile = "context.yaml"

func loadNotes(t *testing.T, text string) profile.Notes {
	t.Helper()
	path := writeFile(t, notesFile, text)

	notes, err := profile.LoadNotes(path)
	if err != nil {
		t.Fatal(err)
	}
	return notes
}

func checkNotesProblems(t *testing.T, notes profile.Notes, err error, want ...config.Problem) {
	t.Helper()
	if notes.About != "" || notes.Documents != nil {
		t.Error("invalid notes returned partial content")
	}
	checkCandidateProblems(t, err, want...)
}

func checkCandidateProblems(t *testing.T, err error, want ...config.Problem) {
	t.Helper()
	invalid, ok := errors.AsType[*config.InvalidError](err)
	if !ok {
		t.Fatalf("error = %v, want invalid config", err)
	}
	if !slices.EqualFunc(invalid.Problems, want, func(got, want config.Problem) bool {
		return got.Location == want.Location && got.Kind == want.Kind && got.Line == want.Line && got.Limit == want.Limit && slices.Equal(got.Allowed, want.Allowed)
	}) {
		t.Errorf("problems = %+v, want %+v", invalid.Problems, want)
	}
}

func TestShouldOmitMissingNotes(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), notesFile)

	notes, err := profile.LoadNotes(path)

	if err != nil || notes.About != "" || notes.Documents != nil {
		t.Errorf("missing notes = %+v, %v, want zero notes and nil", notes, err)
	}
}

func TestShouldKeepEmptyNotes(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"should allow empty mapping": "{}", "should allow empty list": "docs: []", "should allow null about": "about: null"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			notes := loadNotes(t, text)

			ids := notes.IDs()

			block, ok := notes.Text()

			if notes.About != "" || notes.Documents != nil || len(ids) != 0 || block != "" || ok {
				t.Errorf("empty notes = %+v, text = %q, %t", notes, block, ok)
			}
		})
	}
}

func TestShouldPreserveNotesTreeError(t *testing.T) {
	t.Parallel()
	path := writeFile(t, notesFile, "about: A\ndocs: [@x]\n")

	got, err := profile.LoadNotes(path)

	checkNotesProblems(t, got, err, config.Problem{Location: notesFile, Kind: config.NotYAML, Line: 2})
}

func TestShouldKeepScalarSpelling(t *testing.T) {
	t.Parallel()
	text := strings.NewReplacer("CV", "123", "Go", "''").Replace(singleDocument)
	want := []profile.Document{{ID: "doc_a", Name: "123", AddedAt: "2024-02-29"}}

	notes := loadNotes(t, "about: true\n"+text)

	if notes.About != "true" || !slices.Equal(notes.Documents, want) {
		t.Errorf("notes = %+v, want true and %+v", notes, want)
	}
}

func TestShouldStopAfterFieldErrors(t *testing.T) {
	t.Parallel()
	path := writeFile(t, notesFile, "extra: 1\nabout: []\ndocs: [7, {other: x, id: X, name: ' ', text: null}]")

	got, err := profile.LoadNotes(path)

	checkNotesProblems(t, got, err,
		config.Problem{Location: "extra", Kind: config.UnknownKey},
		config.Problem{Location: "about", Kind: config.NotText},
		config.Problem{Location: "docs.0", Kind: config.NotSection},
		config.Problem{Location: "docs.1.other", Kind: config.UnknownKey},
		config.Problem{Location: "docs.1.name", Kind: config.Required},
		config.Problem{Location: "docs.1.text", Kind: config.Required},
		config.Problem{Location: "docs.1.added_at", Kind: config.Required})
}

func TestShouldRequireDocumentFields(t *testing.T) {
	t.Parallel()
	path := writeFile(t, notesFile, "docs: [{}]")

	got, err := profile.LoadNotes(path)

	checkNotesProblems(t, got, err,
		config.Problem{Location: "docs.0.id", Kind: config.Required},
		config.Problem{Location: "docs.0.name", Kind: config.Required},
		config.Problem{Location: "docs.0.text", Kind: config.Required},
		config.Problem{Location: "docs.0.added_at", Kind: config.Required})
}

func letters(count int) string {
	return strings.Repeat("\U00010400", count)
}

func limitNotes(count int) profile.Notes {
	notes := profile.Notes{About: letters(4000)}
	for _, suffix := range "abcdefghijk"[:count] {
		document := profile.Document{ID: "doc_" + string(suffix), Name: "CV", AddedAt: "2024-02-29"}
		if len(notes.Documents) < 3 {
			document.Text = letters(12000)
		}
		notes.Documents = append(notes.Documents, document)
	}
	return notes
}

func notesYAML(notes profile.Notes) string {
	var text strings.Builder
	fmt.Fprintf(&text, "about: %s\ndocs:\n", notes.About)
	for _, document := range notes.Documents {
		fmt.Fprintf(&text, "  - {id: %s, name: %s, text: '%s', added_at: %s}\n", document.ID, document.Name, document.Text, document.AddedAt)
	}
	return text.String()
}

func TestShouldAcceptExactLimits(t *testing.T) {
	t.Parallel()
	want := limitNotes(10)
	for i := range want.Documents {
		want.Documents[i].Name = letters(120)
	}
	want.Documents[9].ID = "doc_" + strings.Repeat("a", 36)

	got := loadNotes(t, notesYAML(want))

	if got.About != want.About || !slices.Equal(got.Documents, want.Documents) {
		t.Error("notes changed at exact limits")
	}
}

func TestShouldReportExcessInFileOrder(t *testing.T) {
	t.Parallel()
	notes := limitNotes(11)
	notes.About = letters(4001)
	notes.Documents[0].Name = letters(121)
	notes.Documents[0].Text = letters(12001)
	path := writeFile(t, notesFile, notesYAML(notes))

	got, err := profile.LoadNotes(path)

	checkNotesProblems(t, got, err,
		config.Problem{Location: "about", Kind: config.TooLong, Limit: "4000"},
		config.Problem{Location: "docs", Kind: config.TooMany, Limit: "10"},
		config.Problem{Location: "docs.0.name", Kind: config.TooLong, Limit: "120"},
		config.Problem{Location: "docs.0.text", Kind: config.TooLong, Limit: "12000"},
		config.Problem{Location: notesFile, Kind: config.TooLong, Limit: "40000"})
}

func pairedDocuments(second string) string {
	return strings.TrimSuffix(singleDocument, "]") + ", " + strings.TrimPrefix(second, "docs: [")
}

func TestShouldRejectInvalidDocumentIDs(t *testing.T) {
	t.Parallel()
	pair := pairedDocuments(singleDocument)
	for name, id := range map[string]string{
		"should reject missing suffix":   "doc_",
		"should reject uppercase suffix": "doc_A",
		"should reject long suffix":      "doc_" + strings.Repeat("a", 37),
		"should reject wrong prefix":     "xdoc_a",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, notesFile, strings.ReplaceAll(pair, "doc_a", id))

			got, err := profile.LoadNotes(path)

			checkNotesProblems(t, got, err,
				config.Problem{Location: "docs.0.id", Kind: config.NotDocID},
				config.Problem{Location: "docs.1.id", Kind: config.NotDocID})
		})
	}
}

func TestShouldRejectDuplicateDocumentID(t *testing.T) {
	t.Parallel()
	path := writeFile(t, notesFile, pairedDocuments(singleDocument))

	got, err := profile.LoadNotes(path)

	checkNotesProblems(t, got, err, config.Problem{Location: "docs.1.id", Kind: config.DuplicateKey})
}

func TestShouldRejectInvalidDates(t *testing.T) {
	t.Parallel()
	for _, date := range []string{"0000-01-01", "2023-02-29", "2024-2-09"} {
		t.Run("should reject "+date, func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, notesFile, strings.ReplaceAll(singleDocument, "2024-02-29", date))

			got, err := profile.LoadNotes(path)

			checkNotesProblems(t, got, err, config.Problem{Location: "docs.0.added_at", Kind: config.NotDate})
		})
	}
}
