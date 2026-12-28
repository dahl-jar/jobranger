package logstests

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
)

func TestShouldKeepNewLogsPrivate(t *testing.T) {
	t.Parallel()
	ancestor := t.TempDir()
	setMode(t, ancestor, 0o755)
	parent := filepath.Join(ancestor, "state")
	dir := filepath.Join(parent, "logs")
	writer := logs.New(dir, fixedTime)

	writer.SettingsReadFailed(logs.ConfigMissing)

	for path, want := range map[string]os.FileMode{ancestor: 0o755, parent: 0o700, dir: 0o700, filepath.Join(dir, today): 0o600} {
		wantMode(t, path, want)
	}
}

func TestShouldTightenExposedLogs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := putDay(t, dir, today, previousLine)
	setMode(t, dir, 0o755)
	setMode(t, path, 0o644)
	writer := logs.New(dir, fixedTime)

	writer.SettingsReadFailed(logs.ConfigMissing)

	wantMode(t, dir, 0o700)
	wantMode(t, path, 0o600)
	const want = previousLine + `{"ts":"2026-12-28T14:15:33\u002B00:00","level":"warning","logger":"commands.configShow","event":"settings.read_failed","run_id":null,"failure":"config_missing"}` + "\n"
	wantDay(t, path, want)
}

func TestShouldLeaveLinkedFileAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := putDay(t, dir, "target", "untouched")
	setMode(t, target, 0o644)
	if err := os.Symlink(target, filepath.Join(dir, today)); err != nil {
		t.Fatal(err)
	}
	writer := logs.New(dir, fixedTime)

	writer.SettingsReadFailed(logs.ConfigInvalid)

	wantDay(t, target, "untouched")
	wantMode(t, target, 0o644)
}

func TestShouldSkipNamedPipe(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, today)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Close(reader); err != nil {
			t.Error(err)
		}
	})
	writer := logs.New(dir, fixedTime)

	writer.SettingsReadFailed(logs.OutputFailed)

	var first [1]byte
	if count, err := syscall.Read(reader, first[:]); err != nil || count != 0 {
		t.Errorf("pipe read = %d, %v, want EOF", count, err)
	}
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

	if err != nil || len(output) != 0 {
		t.Errorf("child exit: %v, output: %q", err, output)
	}
	wantDay(t, path, "blocked")
}
