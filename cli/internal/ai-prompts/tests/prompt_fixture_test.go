package aipromptstests

import (
	"os"
	"testing"
)

const (
	golden      = "../../../../dotnet/cli/tests/Jobranger.Cli.Tests/Golden/"
	profilePath = "../../../../messages/fixtures/cli/matching/profile_user.yaml"
)

func goldenText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(golden + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
