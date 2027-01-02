package aiservicestests

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const maxTokenCount = 1_000_000_000

const localOrigin = "http://127.0.0.1:11434"

type setupTransport func(*http.Request) (*http.Response, error)

func (send setupTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		defer request.Body.Close()
	}
	return send(request)
}

func serviceResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func serviceSetup(service, id string, send setupTransport) aiservices.Setup {
	return aiservices.Setup{
		Settings:  config.Model{Provider: service, Model: &id, OllamaURL: localOrigin},
		Key:       fixtureKey,
		Transport: func(bool) http.RoundTripper { return send },
		Random:    func() float64 { return 0 },
	}
}

func fixtureKey(string) (string, bool) { return " abcdefghijkl ", true }

func serviceClient(t *testing.T, setup aiservices.Setup) aiservices.Client {
	t.Helper()
	client, err := aiservices.New(setup)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

const providerFixtures = "dotnet/cli/tests/Jobranger.Cli.Tests/"

func fixtureFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../../" + path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixturePrompt(t *testing.T, schema string) aiservices.Prompt {
	t.Helper()
	var prompt aiservices.Prompt
	decodeFixture(t, providerFixtures+"TestData/Providers/prompt.json", &prompt)
	prompt.Schema = fixtureFile(t, schema)
	return prompt
}

func checkServiceError(t *testing.T, err error, want airequests.Error) {
	t.Helper()
	failure, ok := errors.AsType[*airequests.Error](err)
	if !ok || *failure != want {
		t.Errorf("error = %#v, want %+v", err, want)
	}
}

func decodeFixture(t *testing.T, path string, target any) {
	t.Helper()
	if err := json.Unmarshal(fixtureFile(t, path), target); err != nil {
		t.Fatal(err)
	}
}
