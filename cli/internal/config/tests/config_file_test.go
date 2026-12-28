package configtests

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

func TestShouldKeepDecodedText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(dir, "source")
	if err := os.WriteFile(target, []byte("\ufeff\ufefflanguage: nb\r\n# blå\r# end\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}

	got, err := config.ReadText(path)
	if err != nil {
		t.Fatal(err)
	}

	const want = "\ufefflanguage: nb\n# blå\n# end\n\n"
	if got != want {
		t.Errorf("ReadText() = %q, want %q", got, want)
	}
}

func TestShouldDistinguishMissingSettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "broken.yaml")
	if err := os.WriteFile(file, []byte("language: \xff"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		path string
		kind config.Kind
	}{
		{name: "should report missing parent", path: filepath.Join(dir, "absent", "config.yaml")},
		{name: "should report missing settings below regular file", path: filepath.Join(file, "config.yaml")},
		{name: "should reject directory at filename", path: dir, kind: config.Unreadable},
		{name: "should reject invalid UTF-8", path: file, kind: config.NotUTF8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			text, err := config.ReadText(tc.path)

			if text != "" {
				t.Errorf("ReadText() returned %q on failure", text)
			}
			if tc.kind == 0 {
				if !errors.Is(err, config.ErrMissing) {
					t.Errorf("ReadText() error = %v, want ErrMissing", err)
				}
				return
			}
			failure, ok := errors.AsType[*config.InvalidError](err)
			if !ok || len(failure.Problems) != 1 {
				t.Fatalf("ReadText() error = %#v, want one config problem", err)
			}
			problem := failure.Problems[0]
			if problem.Kind != tc.kind || problem.Location != filepath.Base(tc.path) || problem.Line != 0 || problem.Allowed != nil {
				t.Errorf("got %+v, want only %v at %q", problem, tc.kind, filepath.Base(tc.path))
			}
		})
	}
}
