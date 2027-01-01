package searchwordstests

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
)

func TestShouldMatchCatalogueTitles(t *testing.T) {
	t.Parallel()
	const directory = "../../../../dotnet/cli/tests/Jobranger.Cli.Tests/TestData/Catalogue/"
	plan := searchwords.PlanFor(config.Targets{})
	for _, fixture := range []struct {
		name, filename string
		rows           int
		want           bool
	}{
		{"should match", "developer_titles.txt", 84, true},
		{"should reject", "other_titles.txt", 107, false},
	} {
		contents, err := os.ReadFile(directory + fixture.filename)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(bytes.NewReader(contents))
		rows := 0
		for scanner.Scan() {
			rows++
			title := scanner.Text()
			t.Run(fmt.Sprintf("%s %s:%d", fixture.name, fixture.filename, rows), func(t *testing.T) {
				t.Parallel()

				actual := plan.TitleMatches(title)

				if actual != fixture.want {
					t.Errorf("TitleMatches(%q) = %t, want %t", title, actual, fixture.want)
				}
			})
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
		if rows != fixture.rows {
			t.Errorf("%s: got %d rows, want %d", fixture.filename, rows, fixture.rows)
		}
	}
}

func TestShouldFindSelectedRolePrefixes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		roles           []string
		matches, misses []string
	}{
		{"should use the general title words", nil, []string{"Internasjonal", "Java System"}, []string{"Java", "System", "Unity Gameplay", "ASP.NET", "xintern", ""}},
		{"should match backend prefixes", []string{"backend"}, []string{"ASP.NET", "javascript"}, nil},
		{"should match game prefixes", []string{"game"}, []string{"Unity Gameplay"}, nil},
		{"should match mobile prefixes", []string{"mobile"}, []string{"Apparat"}, nil},
		{"should match data engineering prefixes", []string{"data_engineering"}, []string{"database"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan := searchwords.PlanFor(config.Targets{Subfields: tc.roles})

			for _, example := range titleCases(tc.matches, tc.misses) {
				actual := plan.TitleMatches(example.title)

				checkTitle(t, example, actual)
			}
		})
	}
}

func TestShouldExcludeSingleTradePrefixes(t *testing.T) {
	t.Parallel()
	matches := []string{"byggprosjektingeniør", "elektro-ingeniør", "xtech lead", "xtech-lead", "xtechlead", "byggingeniør og xutvikler"}
	for _, ending := range []string{"", "e", "en", "ne", "er", "ene", "s"} {
		matches = append(matches, "xutvikler"+ending)
	}
	misses := []string{"prosessingeniører", "byggingeniør", "xtech leadsx", "xdeveloper2"}
	plan := searchwords.PlanFor(config.Targets{})

	for _, example := range titleCases(matches, misses) {
		actual := plan.TitleMatches(example.title)

		checkTitle(t, example, actual)
	}
}

func TestShouldRespectTitleWordBorders(t *testing.T) {
	t.Parallel()
	matches := []string{"(IKT)", "IT-konsulent"}
	misses := []string{"øintern", "it", "AI_", "xIT", "IT2"}
	plan := searchwords.PlanFor(config.Targets{})

	for _, example := range titleCases(matches, misses) {
		actual := plan.TitleMatches(example.title)

		checkTitle(t, example, actual)
	}
}

type titleCase struct {
	title string
	want  bool
}

func titleCases(matches, misses []string) []titleCase {
	cases := make([]titleCase, 0, len(matches)+len(misses))
	for _, title := range matches {
		cases = append(cases, titleCase{title, true})
	}
	for _, title := range misses {
		cases = append(cases, titleCase{title, false})
	}
	return cases
}

func checkTitle(t *testing.T, example titleCase, actual bool) {
	t.Helper()
	action := "reject"
	if example.want {
		action = "match"
	}
	t.Run(fmt.Sprintf("should %s %q", action, example.title), func(t *testing.T) {
		t.Parallel()
		if actual != example.want {
			t.Errorf("TitleMatches(%q) = %t, want %t", example.title, actual, example.want)
		}
	})
}

func TestShouldLimitTitleLength(t *testing.T) {
	t.Parallel()
	plan := searchwords.PlanFor(config.Targets{})
	title := "IT " + strings.Repeat("ø", 997)

	atLimit := plan.TitleMatches(title)
	overLimit := plan.TitleMatches(title + "!")

	if !atLimit {
		t.Error("rejected 1000 code points")
	}
	if overLimit {
		t.Error("accepted 1001 code points")
	}
}
