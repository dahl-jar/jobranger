package commandstests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/commands"
)

func setup(t *testing.T, language string) (commands.Environment, string) {
	t.Helper()
	root := t.TempDir()
	values := map[string]string{"HOME": root, "JOBRANGER_CONFIG_DIR": filepath.Join(root, "c"), "JOBRANGER_STATE_DIR": filepath.Join(root, "s"), "LC_ALL": language}
	return commands.Environment{
		Lookup: func(name string) (string, bool) { value, ok := values[name]; return value, ok },
		Stdout: new(bytes.Buffer), Stderr: new(bytes.Buffer),
		Now:     func() time.Time { return time.Date(2026, time.December, 28, 12, 0, 0, 0, time.UTC) },
		Version: "0.1.0",
	}, root
}

func installConfig(t *testing.T, root, fixture string) string {
	t.Helper()
	path := filepath.Join(root, "c", "config.yaml")
	if fixture == "folder" {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return ""
	}
	if fixture == "" {
		return ""
	}
	source, err := os.ReadFile(filepath.Join("../../../../dotnet/cli/tests/Jobranger.Cli.Tests/TestData/Config", fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, source, 0o600); err != nil {
		t.Fatal(err)
	}
	return string(source)
}

func brokenOutput(t *testing.T, cause error) io.Writer {
	t.Helper()
	reader, writer := io.Pipe()
	if err := reader.CloseWithError(fmt.Errorf("write stdout: %w", cause)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	return writer
}

func wantResult(t *testing.T, environment commands.Environment, status, wantStatus int, stdout, stderr string) {
	t.Helper()
	if status != wantStatus {
		t.Errorf("exit = %d, want %d", status, wantStatus)
	}
	if output := fmt.Sprint(environment.Stdout); output != stdout {
		t.Errorf("stdout = %q, want %q", output, stdout)
	}
	if output := fmt.Sprint(environment.Stderr); output != stderr {
		t.Errorf("stderr = %q, want %q", output, stderr)
	}
}

type record struct {
	Logger  string `json:"logger"`
	Event   string `json:"event"`
	Failure string `json:"failure"`
}

func wantLogs(t *testing.T, root string, expected ...record) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "s", "logs", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var records []record
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for line := range bytes.Lines(content) {
			var entry record
			if err := json.Unmarshal(line, &entry); err != nil {
				t.Fatal(err)
			}
			records = append(records, entry)
		}
	}
	if !slices.Equal(records, expected) {
		t.Errorf("log records = %+v, want %+v", records, expected)
	}
}

func wantFailedOutput(t *testing.T, environment commands.Environment, status, wantStatus int) {
	t.Helper()
	if status != wantStatus {
		t.Errorf("exit = %d, want %d", status, wantStatus)
	}
	if output := fmt.Sprint(environment.Stderr); output != "" {
		t.Errorf("stderr = %q, want empty", output)
	}
}
