package aiservicestests

import (
	"errors"
	"testing"

	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
)

const missingSelection = "no model chosen, run init to pick a provider and model"

func checkSetupError(t *testing.T, err error, want string) {
	t.Helper()
	failure, ok := errors.AsType[*aiservices.SetupError](err)
	if !ok || failure.Message != want || failure.Error() != want {
		t.Errorf("setup error = %#v, want *SetupError %q", err, want)
	}
}

func TestShouldReadOnlyNamedEnvironmentKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, name, variable, value string
		found                          bool
	}{
		{"anthropic", "anthropic_api_key", "ANTHROPIC_API_KEY", "a", true},
		{"openai", "openai_api_key", "OPENAI_API_KEY", "", false},
		{"openrouter", "openrouter_api_key", "OPENROUTER_API_KEY", " \t", true},
	} {
		t.Run("should read "+tc.variable, func(t *testing.T) {
			t.Parallel()
			name, ok := aiservices.KeyName(tc.service)
			if !ok || name != tc.name {
				t.Fatalf("KeyName = %q,%t, want %q,true", name, ok, tc.name)
			}
			var reads int
			lookup := aiservices.EnvironmentKey(func(variable string) string {
				reads++
				if variable != tc.variable {
					t.Errorf("read %q, want %q", variable, tc.variable)
				}
				return tc.value
			})
			if value, found := lookup(name); value != tc.value || found != tc.found || reads != 1 {
				t.Errorf("lookup = %q,%t in %d reads, want %q,%t in one", value, found, reads, tc.value, tc.found)
			}
		})
	}
	for _, service := range []string{"ollama", "OpenAI"} {
		if name, ok := aiservices.KeyName(service); name != "" || ok {
			t.Errorf("KeyName(%q) = %q,%t, want no name", service, name, ok)
		}
	}
	lookup := aiservices.EnvironmentKey(func(name string) string { t.Fatalf("unexpected read of %q", name); return "" })
	if value, found := lookup("PATH"); value != "" || found {
		t.Errorf("unexpected PATH result %q,%t", value, found)
	}
}

func TestShouldRejectInvalidSavedKeys(t *testing.T) {
	t.Parallel()
	const ascii = "OpenAI API key must be printable ASCII"
	for _, tc := range []struct {
		name, service, saved string
		found                bool
		message              string
	}{
		{"empty", "openai", "", true, "no API key saved for OpenAI"},
		{"short", "openai", "abcdefghijk", true, "OpenAI API key is too short"},
		{"space before length", "openai", "a b", true, ascii},
		{"unicode", "openai", "abcdefghijké", true, ascii},
		{"delete", "openai", "abcdefghijkl\x7f", true, ascii},
		{"separator", "openai", "\x1cabcdefghijkl", true, ascii},
		{"missing", "anthropic", "abcdefghijkl", false, "no API key saved for Anthropic"},
		{"short router", "openrouter", "a", true, "OpenRouter API key is too short"},
		{"unknown", "other", "abcdefghijkl", true, missingSelection},
	} {
		t.Run("should reject "+tc.name, func(t *testing.T) {
			t.Parallel()
			key, err := aiservices.RequireKey(tc.service, tc.saved, tc.found)
			if key != "" {
				t.Error("returned a rejected key")
			}
			checkSetupError(t, err, tc.message)
		})
	}
}

func TestShouldKeepPrintableKeyBoundaries(t *testing.T) {
	t.Parallel()
	const found = true
	if key, err := aiservices.RequireKey("openai", "\u00a0!abcdefghij~\t", found); err != nil || key != "!abcdefghij~" {
		t.Errorf("printable boundary key changed: %v", err)
	}
	if key, err := aiservices.RequireKey("ollama", "", !found); err != nil || key != "" {
		t.Errorf("expected no Ollama key: %v", err)
	}
}
