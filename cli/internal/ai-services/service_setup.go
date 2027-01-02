package aiservices

import (
	"net/http"
	"strings"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

type Setup struct {
	Settings       config.Model
	Key            func(name string) (string, bool)
	SupportsEffort bool
	Transport      func(useProxy bool) http.RoundTripper
	Retries        int
	Random         func() float64
}

type SetupError struct{ Message string }

const noModel = "no model chosen, run init to pick a provider and model"

func (failure *SetupError) Error() string { return failure.Message }

func New(setup Setup) (Client, error) {
	settings := setup.Settings
	if settings.Provider == "" || settings.Model == nil || strings.TrimSpace(*settings.Model) == "" {
		return nil, &SetupError{Message: noModel}
	}
	id := *settings.Model
	if settings.Provider == Ollama {
		return newOllama(id, settings.OllamaURL, setup.requests)
	}
	key, err := setup.savedKey()
	if err != nil {
		return nil, err
	}
	requests := setup.requests()
	if settings.Provider == Anthropic {
		return newAnthropic(id, key, setup.SupportsEffort, requests), nil
	}
	return newOpenAI(settings.Provider, id, key, setup.SupportsEffort, requests), nil
}

func (setup Setup) savedKey() (string, error) {
	service := setup.Settings.Provider
	name, ok := KeyName(service)
	if !ok {
		return "", &SetupError{Message: noModel}
	}
	saved, found := setup.Key(name)
	return RequireKey(service, saved, found)
}

func (setup Setup) requests() *airequests.Client {
	service := setup.Settings.Provider
	transport := setup.Transport(service != Ollama)
	limits := airequests.OpenAILimits()
	if service == Anthropic {
		limits = airequests.AnthropicLimits()
	}
	limits.Retries = setup.Retries
	return airequests.NewClient(transport, limits, setup.Random)
}
