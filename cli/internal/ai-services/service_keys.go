package aiservices

import (
	"strings"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

const (
	anthropicKey  = "anthropic_api_key"
	openAIKey     = "openai_api_key"
	openRouterKey = "openrouter_api_key"
	minKeyLength  = 12
)

func KeyName(service string) (string, bool) {
	switch service {
	case Anthropic:
		return anthropicKey, true
	case OpenAI:
		return openAIKey, true
	case OpenRouter:
		return openRouterKey, true
	default:
		return "", false
	}
}

func EnvironmentKey(getenv func(string) string) func(name string) (string, bool) {
	return func(name string) (string, bool) {
		switch name {
		case anthropicKey, openAIKey, openRouterKey:
			value := getenv(strings.ToUpper(name))
			return value, value != ""
		default:
			return "", false
		}
	}
}

func serviceLabel(service string) (string, bool) {
	switch service {
	case Anthropic:
		return "Anthropic", true
	case OpenAI:
		return "OpenAI", true
	case OpenRouter:
		return "OpenRouter", true
	case Ollama:
		return "Ollama", true
	default:
		return "", false
	}
}

func RequireKey(service string, saved string, found bool) (string, error) {
	if service == Ollama {
		return "", nil
	}
	label, ok := serviceLabel(service)
	if !ok {
		return "", &SetupError{Message: noModel}
	}
	key := strings.TrimSpace(saved)
	if !found || key == "" {
		return "", &SetupError{Message: "no API key saved for " + label}
	}
	for i := range len(key) {
		if key[i] < '!' || key[i] > '~' {
			return "", &SetupError{Message: label + " API key must be printable ASCII"}
		}
	}
	if len(key) < minKeyLength {
		return "", &SetupError{Message: label + " API key is too short"}
	}
	return key, nil
}

func rejectedKey(reply airequests.Reply, anthropic bool, label, id, key string) (KeyResult, error) {
	failure := airequests.StatusError(reply, anthropic, key)
	switch failure.Kind {
	case airequests.Auth:
		return KeyResult{Message: label + " rejected the key"}, nil
	case airequests.NotFound:
		return KeyResult{Message: label + " has no model named " + id}, nil
	case airequests.BadRequest:
		message := label + " refused the key check. Check the key and its workspace or project settings"
		if detail := airequests.Detail(reply.Body, key); detail != "" {
			message += ". " + label + " said: " + detail
		}
		return KeyResult{Message: message}, nil
	case airequests.RateLimit, airequests.Overloaded, airequests.Server, airequests.Connection:
	}
	return KeyResult{}, failure
}
