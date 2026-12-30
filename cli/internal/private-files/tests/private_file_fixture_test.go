package privatefilestests

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func runChild(t *testing.T, scenario string, dir string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run", "^"+t.Name()+"$")
	cmd.Env = []string{"HOME=" + t.TempDir(), "PRIVATE_SCENARIO=" + scenario, "PRIVATE_DIR=" + dir, "GORACE=atexit_sleep_ms=0"}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", scenario, err, output)
	}
	return nil
}

func checkFile(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantMode(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	checkFile(t, err)
	if got := info.Mode() &^ fs.ModeType; got != mode {
		t.Errorf("%s mode %v, want %v", path, got, mode)
	}
}

func wantReason(t *testing.T, err error, path, reason string) {
	t.Helper()
	var failure *privatefiles.FileError
	if !errors.As(err, &failure) || failure.Path != path || failure.Reason != reason || err.Error() != "file cannot be used path="+path+" reason="+reason {
		t.Fatalf("got %v, want FileError at %s: %s", err, path, reason)
	}
}

func wantFolderError(t *testing.T, err error, path string, isFile bool, reason string) {
	t.Helper()
	var failure *privatefiles.FolderError
	if !errors.As(err, &failure) || failure.Path != path || failure.IsFile != isFile || err.Error() != "folder cannot be used path="+path+" reason="+reason {
		t.Fatalf("got %v, want FolderError at %s (file=%t): %s", err, path, isFile, reason)
	}
}

func wantCause(t *testing.T, err, cause error) {
	t.Helper()
	if !errors.Is(err, cause) {
		t.Fatalf("got %v, want cause %v", err, cause)
	}
}

func wantContents(t *testing.T, path, content string) {
	t.Helper()
	data, err := os.ReadFile(path)
	checkFile(t, err)
	if string(data) != content {
		t.Errorf("%s contains %q, want %q", path, data, content)
	}
}

func wantEntries(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	checkFile(t, err)
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	slices.Sort(names)
	if !slices.Equal(got, names) {
		t.Errorf("%s contains %q, want %q", dir, got, names)
	}
}

func wantLink(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	checkFile(t, err)
	if got != target {
		t.Errorf("%s links to %q, want %q", path, got, target)
	}
}

func seedFile(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	checkFile(t, os.WriteFile(path, []byte(content), 0o600))
	checkFile(t, os.Chmod(path, mode))
}

type changes []privatefiles.Tightened

func (events *changes) record(event privatefiles.Tightened) { *events = append(*events, event) }
func (events changes) want(t *testing.T, want ...privatefiles.Tightened) {
	t.Helper()
	if !slices.Equal(events, want) {
		t.Errorf("reports %v, want %v", events, want)
	}
}
