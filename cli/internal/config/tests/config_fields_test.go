package configtests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

func TestShouldKeepOriginalProjectPosition(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "extra: x\nprojects: [7, {id: X, bad: a}]", "projects")

	projects := reader.Sections("projects", "id")

	if len(projects) != 1 {
		t.Fatalf("projects = %d, want 1", len(projects))
	}

	id := projects[0].RequiredText("id")

	if id != "X" {
		t.Errorf("id = %q, want X", id)
	}

	projects[0].Fail("id", config.NotEvidenceID)

	err := reader.Err()

	wantProblems(t, err,
		config.Problem{Location: "extra", Kind: config.UnknownKey},
		config.Problem{Location: "projects.0", Kind: config.NotSection},
		config.Problem{Location: "projects.1.bad", Kind: config.UnknownKey},
		config.Problem{Location: "projects.1.id", Kind: config.NotEvidenceID})
}

func TestShouldKeepLimitDetails(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "{}")

	reader.Fail("docs", config.TooMany, "10")
	first := reader.Err()
	reader.Fail("about", config.TooLong, "4000")

	second := reader.Err()

	docs := config.Problem{Location: "docs", Kind: config.TooMany, Limit: "10"}
	wantProblems(t, first, docs)
	wantProblems(t, second, docs, config.Problem{Location: "about", Kind: config.TooLong, Limit: "4000"})
}

func TestShouldReadDocumentText(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "about: 7\nadded_at: 2026-01-01", "about", "added_at")

	got := reader.Text("about")

	if got == nil || *got != "7" {
		t.Errorf("about = %v, want 7", got)
	}

	got = reader.Text("added_at")

	if got == nil || *got != "2026-01-01" {
		t.Errorf("added_at = %v, want 2026-01-01", got)
	}

	err := reader.Err()
	if err != nil {
		t.Fatal(err)
	}
}

func TestShouldDistinguishBlankContentFromMissingText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		about      *string
		content    string
	}{
		{"should report missing fields", "{}", nil, ""},
		{"should report null fields", "about: null\nname: null\ntext: null", nil, ""},
		{"should preserve empty content", "about: ''\nname: ''\ntext: ''", new(""), ""},
		{"should preserve blank content", "about: ' '\nname: ' '\ntext: ' '", new(" "), " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fields := openProfile(t, tc.text, "about", "name", "text")

			got := fields.Text("about")

			if (got == nil) != (tc.about == nil) || got != nil && *got != *tc.about {
				t.Errorf("about = %v, want %v", got, tc.about)
			}

			name := fields.RequiredText("name")

			if name != "" {
				t.Errorf("name = %q, want empty", name)
			}

			content := fields.RequiredContent("text")

			if content != tc.content {
				t.Errorf("text = %q, want %q", content, tc.content)
			}
			want := []config.Problem{{Location: "name", Kind: config.Required}}
			if tc.about == nil {
				want = append(want, config.Problem{Location: "text", Kind: config.Required})
			}

			err := fields.Err()

			wantProblems(t, err, want...)
		})
	}
}

func TestShouldRejectNonTextContent(t *testing.T) {
	t.Parallel()
	reader := openProfile(t, "text: []", "text")

	got := reader.RequiredContent("text")

	if got != "" {
		t.Errorf("text = %q, want empty", got)
	}

	err := reader.Err()

	wantProblems(t, err, config.Problem{Location: "text", Kind: config.NotText})
}
