package logstests

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const today = "2026-12-28.jsonl"

func fixedTime() time.Time {
	return time.Date(2026, 12, 28, 14, 15, 33, 999999999, time.UTC)
}

func putDay(t *testing.T, dir, name, contents string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func wantDay(t *testing.T, path, want string) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != want {
		t.Errorf("%s = %q, want %q", path, contents, want)
	}
}

func wantMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}

func setMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func wantSilence(t *testing.T, output []byte, err error) {
	t.Helper()
	if err != nil || len(output) != 0 {
		t.Errorf("child exit: %v, output: %q", err, output)
	}
}
