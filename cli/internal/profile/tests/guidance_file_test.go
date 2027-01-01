package profiletests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/profile"
)

const guidanceFile = "guidance.md"

func TestShouldAllowMissingGuidance(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), guidanceFile)

	got, err := profile.LoadGuidance(path)

	if got != "" || err != nil {
		t.Errorf("missing guidance = %q, %v, want empty and nil", got, err)
	}
}

func TestShouldRejectInvalidGuidance(t *testing.T) {
	t.Parallel()
	directory := filepath.Join(t.TempDir(), guidanceFile)
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := writeFile(t, "parent", "")
	link := filepath.Join(t.TempDir(), guidanceFile)
	if err := os.Symlink("missing", link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		kind       config.Kind
		limit      string
		line       int
	}{
		{"should reject a directory", directory, config.Unreadable, "", 0},
		{"should reject a file as parent", filepath.Join(parent, guidanceFile), config.Unreadable, "", 0},
		{"should reject a link to a missing file", link, config.Unreadable, "", 0},
		{"should reject malformed guidance", writeFile(t, guidanceFile, "\xc3("), config.NotUTF8, "", 0},
		{"should count blank lines", writeFile(t, guidanceFile, "\n\n\U0001F600"), config.PictureSign, "", 3},
		{"should count CRLF once", writeFile(t, guidanceFile, "\r\n\r\n\U0001F600"), config.PictureSign, "", 3},
		{"should reject overlong guidance", writeFile(t, guidanceFile, letters(12001)), config.TooLong, "12000", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := profile.LoadGuidance(tc.path)

			checkCandidateProblems(t, err, config.Problem{Location: guidanceFile, Kind: tc.kind, Limit: tc.limit, Line: tc.line})
			if got != "" {
				t.Errorf("invalid guidance = %q, want empty", got)
			}
		})
	}
}

func TestShouldNormalizeBeforeCounting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should remove marks before joining lines", "\u001c\uFEFFA\r\uFEFF\nB\rC\r\nD\uFEFF ", "A\nB\nC\nD"},
		{"should trim before counting", " " + letters(12000) + "\r\n", letters(12000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, guidanceFile, tc.input)

			got, err := profile.LoadGuidance(path)

			if err != nil || got != tc.want {
				t.Errorf("guidance = %q, %v, want %q and nil", got, err, tc.want)
			}
		})
	}
}
