package profiletests

import (
	"os"
	"path/filepath"
	"testing"
)

const minimalProfile = "summary: s\nprofessional_years: 1\n"

const singleDocument = "docs: [{id: doc_a, name: CV, text: Go, added_at: 2024-02-29}]"

const profileFiles = "../../../../dotnet/cli/tests/Jobranger.Cli.Tests"

const profileRowsPath = profileFiles + "/Golden/Lax/profile.json"

const datedInput = profileFiles + "/TestData/Matching/profile_dated.yaml"

const datedText = profileFiles + "/Golden/Profiles/profile-dated.txt"

func writeFile(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
