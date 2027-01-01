package profiletests

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

func TestShouldMatchProfileExamples(t *testing.T) {
	t.Parallel()
	rows := readProfileRows(t)
	if len(rows) != 1123 {
		t.Fatalf("got %d profile examples, want 1123", len(rows))
	}
	for _, row := range rows {
		t.Run(row.ID, func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, "profile.yaml", row.YAML)

			candidate, err := profile.Load(path)

			if row.Expect.Errors != nil || row.Expect.Crash != "" && !strings.Contains(row.YAML, "\t") {
				checkProfileErrors(t, err, row)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := profileValue(candidate, row.Field)
			if err != nil {
				t.Fatal(err)
			}
			want, err := expectedProfileValue(row)
			if err != nil {
				t.Fatal(err)
			}
			if !sameProfileValue(got, want) {
				t.Errorf("%s = %#v, want %#v", row.Field, got, want)
			}
		})
	}
}

func TestShouldReportMissingProfile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "profile.yaml")

	got, err := profile.Load(path)

	if !errors.Is(err, config.ErrMissing) || !sameProfileValue(got, profile.Profile{}) {
		t.Errorf("missing file gave %+v, %v; want zero profile and ErrMissing", got, err)
	}
}

func TestShouldRejectInvalidProfiles(t *testing.T) {
	t.Parallel()
	const prefix = minimalProfile + "projects: [{id: aa, name: n, facts: "
	for _, tc := range []struct {
		name, input string
		want        config.Problem
	}{
		{"should preserve the yaml error", minimalProfile + "stack: [@x]\n", config.Problem{Location: "profile.yaml", Kind: config.NotYAML, Line: 3}},
		{"should reject long facts", prefix + letters(1201) + "}]\n", config.Problem{Location: "projects.0.facts", Kind: config.TooLong, Limit: "1200"}},
		{"should reject a supplementary month digit", prefix + "x, start: '𝟚025-01', end: '1999-00'}]\n", config.Problem{Location: "projects.0.start", Kind: config.NotMonth}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, "profile.yaml", tc.input)

			got, err := profile.Load(path)

			checkProfileProblems(t, got, err, tc.want)
		})
	}
}

func TestShouldKeepProblemOrder(t *testing.T) {
	t.Parallel()
	const input = `extra: 1
summary: null
professional_years: -1
education: [{id: about_me, name: n, facts: x}]
experience: [{id: job_a, name: n, facts: x}]
projects:
  - 1
  - {id: X, facts: 2, start: bad, end: 3}
  - {id: job_a, name: n, facts: x, other: a}
  - {id: doc_a, name: n, facts: x}
  - {id: X, name: n, facts: x}
has_master: 2
languages: [1]
stack: null
`
	path := writeFile(t, "profile.yaml", input)

	got, err := profile.Load(path)

	checkProfileProblems(t, got, err,
		config.Problem{Location: "extra", Kind: config.UnknownKey},
		config.Problem{Location: "summary", Kind: config.NotText},
		config.Problem{Location: "professional_years", Kind: config.BelowZero},
		config.Problem{Location: "education.0.id", Kind: config.ReservedID},
		config.Problem{Location: "projects.0", Kind: config.NotSection},
		config.Problem{Location: "projects.2.other", Kind: config.UnknownKey},
		config.Problem{Location: "projects.1.id", Kind: config.NotEvidenceID},
		config.Problem{Location: "projects.1.facts", Kind: config.NotText},
		config.Problem{Location: "projects.1.name", Kind: config.Required},
		config.Problem{Location: "projects.1.start", Kind: config.NotMonth},
		config.Problem{Location: "projects.1.end", Kind: config.NotText},
		config.Problem{Location: "projects.3.id", Kind: config.ReservedID},
		config.Problem{Location: "projects.4.id", Kind: config.NotEvidenceID},
		config.Problem{Location: "projects.2.id", Kind: config.DuplicateKey},
		config.Problem{Location: "projects.4.id", Kind: config.DuplicateKey},
		config.Problem{Location: "has_master", Kind: config.NotBoolean},
		config.Problem{Location: "languages.0", Kind: config.NotText},
		config.Problem{Location: "stack", Kind: config.NotList})
}

func TestShouldLimitFactsByCodePoint(t *testing.T) {
	t.Parallel()
	const prefix = minimalProfile + "projects: [{id: aa, name: n, facts: "
	facts := strings.Repeat("\U00010400", 1200)
	path := writeFile(t, "profile.yaml", prefix+facts+"}]\n")

	got, err := profile.Load(path)

	if err != nil || len(got.Projects) != 1 || got.Projects[0].Facts != facts {
		t.Fatalf("want 1200 unchanged facts characters, got %+v, %v", got, err)
	}
}

func TestShouldKeepMonthSpelling(t *testing.T) {
	t.Parallel()
	const input = minimalProfile + "projects: [{id: aa, name: n, facts: x, start: '٢٠٢٥-١٣', end: '1999-00'}]\n"
	path := writeFile(t, "profile.yaml", input)

	got, err := profile.Load(path)

	if err != nil || len(got.Projects) != 1 {
		t.Fatalf("want one dated project, got %+v, %v", got, err)
	}
	entry := got.Projects[0]
	if entry.Start == nil || *entry.Start != "٢٠٢٥-١٣" || entry.End == nil || *entry.End != "1999-00" {
		t.Error("project months changed")
	}
}

func checkProfileProblems(t *testing.T, got profile.Profile, err error, want ...config.Problem) {
	t.Helper()
	if !sameProfileValue(got, profile.Profile{}) {
		t.Fatalf("want zero profile, got %+v", got)
	}
	checkCandidateProblems(t, err, want...)
}

func checkProfileErrors(t *testing.T, err error, row profileRow) {
	t.Helper()
	invalid, ok := errors.AsType[*config.InvalidError](err)
	if !ok {
		t.Fatalf("want invalid profile, got %v", err)
	}
	if row.Expect.Errors == nil {
		return
	}
	var got []string
	for _, problem := range invalid.Problems {
		got = append(got, problem.Location+" "+problem.Kind.String())
	}
	slices.Sort(got)
	if want := profileProblems(row.Expect.Errors); !slices.Equal(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}
