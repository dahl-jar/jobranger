package jobsourcestests

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

type sourceTransport func(*http.Request) (*http.Response, error)

func (send sourceTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

func sourceFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("../../../../dotnet/cli/tests/Jobranger.Cli.Tests/TestData/Sources", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func sourcePage(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func sourceInput(t *testing.T, send sourceTransport) (jobsources.Input, string) {
	t.Helper()
	directory := t.TempDir()
	started := time.Date(2027, time.January, 8, 0, 0, 0, 0, time.UTC)
	return jobsources.Input{
		Client: webrequests.NewClient(send), RunStarted: started,
		Plan:   searchwords.Plan{LinkedInKeywords: []string{"data engineer"}},
		Places: map[string]string{}, KnownIDs: map[string]bool{},
		Log: logs.New(directory, func() time.Time { return started }),
	}, filepath.Join(directory, "2027-01-08.jsonl")
}

func wantSourceEvent(t *testing.T, path, source, event, code string, status int, reason string) {
	t.Helper()
	line, err := os.ReadFile(path)
	if event == "" && errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"ts": "2027-01-08T00:00:00+00:00", "level": "error", "logger": "commands.run", "event": event, "source": source, "failure": code, "run_id": nil}
	if status != 0 {
		want["status"] = float64(status)
	}
	if reason != "" {
		want["reason"] = reason
	}
	var record map[string]any
	if err := json.Unmarshal(line, &record); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(record, want) {
		t.Errorf("log = %s, want %v", line, want)
	}
}

func wantText(t *testing.T, field string, value *string, expected string) {
	t.Helper()
	if value == nil {
		t.Errorf("%s missing, want %q", field, expected)
	} else if *value != expected {
		t.Errorf("%s = %q, want %q", field, *value, expected)
	}
}
