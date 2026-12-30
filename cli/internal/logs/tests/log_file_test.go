package logstests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
)

func TestShouldKeepNewLogsPrivate(t *testing.T) {
	t.Chdir(t.TempDir())
	ancestor := t.TempDir()
	setMode(t, ancestor, 0o755)
	parent := filepath.Join(ancestor, "state")
	dir := filepath.Join(parent, "logs")
	writer := logs.New(dir, fixedTime)

	writer.SettingsReadFailed(logs.ConfigMissing)

	for path, want := range map[string]os.FileMode{ancestor: 0o755, parent: 0o700, dir: 0o700, filepath.Join(dir, today): 0o600} {
		wantMode(t, path, want)
	}

	logs.New("", fixedTime).SettingsReadFailed(logs.ConfigMissing)

	wantMode(t, today, 0o600)
}

func TestShouldLeaveLinkedFileAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := putDay(t, dir, "target", "untouched")
	setMode(t, target, 0o644)
	if err := os.Symlink(target, filepath.Join(dir, today)); err != nil {
		t.Fatal(err)
	}

	output, err := runSilentChild(t, dir, "yes")

	wantSilence(t, output, err)
	wantDay(t, target, "untouched")
	wantMode(t, target, 0o644)
}

func TestMain(m *testing.M) {
	if dir := os.Getenv("JOBRANGER_TEST_LOG_DIR"); dir != "" {
		writer := logs.New(dir, fixedTime)
		writer.RemoveOldDays()
		if os.Getenv("JOBRANGER_TEST_WARNING") == "yes" {
			writer.SettingsReadFailed(logs.ConfigMissing)
		}
		return
	}
	os.Exit(m.Run())
}

func runSilentChild(t *testing.T, dir, warning string) ([]byte, error) {
	t.Helper()
	child := exec.CommandContext(t.Context(), os.Args[0])
	child.Env = []string{"GOCOVERDIR=" + t.TempDir(), "HOME=" + t.TempDir(), "JOBRANGER_TEST_LOG_DIR=" + dir, "JOBRANGER_TEST_WARNING=" + warning}
	return child.CombinedOutput()
}

func TestShouldStaySilentWhenFolderIsBlocked(t *testing.T) {
	t.Parallel()
	path := putDay(t, t.TempDir(), "logs", "blocked")

	output, err := runSilentChild(t, path, "yes")

	wantSilence(t, output, err)
	wantDay(t, path, "blocked")
}
