package aiservicestests

import (
	"errors"
	"net/http"
	"testing"
	"testing/synctest"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
)

func uncheckedSetup(t *testing.T, service string) aiservices.Setup {
	t.Helper()
	setup := serviceSetup(service, "a", nil)
	setup.Key = func(name string) (string, bool) { t.Fatalf("unexpected lookup %q", name); return "", false }
	setup.Transport = func(bool) http.RoundTripper { t.Fatal("unexpected transport"); return nil }
	return setup
}

func checkRefusedSetup(t *testing.T, client aiservices.Client, err error, want string) {
	t.Helper()
	if client != nil {
		t.Error("returned client for invalid settings")
	}
	checkSetupError(t, err, want)
}

func TestShouldRequireSelectionBeforeLookup(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, service string
		id            *string
	}{
		{"missing service", "", new("a")}, {"missing model", "openai", nil}, {"unknown service", "other", new("a")}, {"empty model", "openai", new("")}, {"blank model", "openai", new("   ")},
	} {
		t.Run("should reject "+tc.name, func(t *testing.T) {
			t.Parallel()
			setup := uncheckedSetup(t, tc.service)
			setup.Settings.Model = tc.id

			client, err := aiservices.New(setup)

			checkRefusedSetup(t, client, err, missingSelection)
		})
	}
}

func TestShouldStopBeforeHTTPForBlankKey(t *testing.T) {
	t.Parallel()
	setup := uncheckedSetup(t, "openai")
	var reads int
	setup.Key = aiservices.EnvironmentKey(func(name string) string {
		reads++
		if name != "OPENAI_API_KEY" {
			t.Fatalf("unexpected variable %q", name)
		}
		return " \t"
	})

	client, err := aiservices.New(setup)

	checkRefusedSetup(t, client, err, "no API key saved for OpenAI")
	if reads != 1 {
		t.Errorf("reads = %d, want 1", reads)
	}
}

func TestShouldSelectServiceForKeyTest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, keyName       string
		proxy                  bool
		address, body, message string
	}{
		{"anthropic", "anthropic_api_key", true, "https://api.anthropic.com/v1/models/a", `{"id":"a"}`, "Key works"},
		{"openai", "openai_api_key", true, "https://api.openai.com/v1/models/a", `{"id":"a"}`, "Key works"},
		{"openrouter", "openrouter_api_key", true, "https://openrouter.ai/api/v1/key", `{"data":{}}`, "Key works"},
		{"ollama", "", false, localOrigin + "/api/tags", `{"models":[{"name":"a"}]}`, "Ollama has a"},
	} {
		t.Run("should select "+tc.service, func(t *testing.T) {
			t.Parallel()
			var reads, transports, calls int
			setup := uncheckedSetup(t, tc.service)
			if tc.keyName != "" {
				setup.Key = func(name string) (string, bool) {
					reads++
					if name != tc.keyName || reads != 1 {
						t.Fatalf("unexpected lookup %q #%d", name, reads)
					}
					return fixtureKey(name)
				}
			}
			setup.Transport = func(proxy bool) http.RoundTripper {
				transports++
				if proxy != tc.proxy {
					t.Errorf("proxy = %t, want %t", proxy, tc.proxy)
				}
				return setupTransport(func(request *http.Request) (*http.Response, error) {
					calls++
					if request.Method != http.MethodGet || request.URL.String() != tc.address {
						t.Errorf("got %s %s, want GET %s", request.Method, request.URL, tc.address)
					}
					if request.Header.Get("Accept") != "application/json" {
						t.Error("expected JSON Accept for key test")
					}
					if tc.keyName == "" {
						if request.Header.Values("Authorization") != nil {
							t.Error("unexpected Ollama authorization")
						}
					} else if request.Header.Get("Authorization") != "Bearer abcdefghijkl" {
						t.Error("wrong bearer key")
					}
					return serviceResponse(http.StatusOK, tc.body), nil
				})
			}

			client := serviceClient(t, setup)

			*setup.Settings.Model = "changed"
			if calls != 0 || transports != 1 || (tc.keyName != "" && reads != 1) {
				t.Fatalf("setup made %d calls, %d transports, %d reads", calls, transports, reads)
			}

			result, err := client.TestKey(t.Context())

			if err != nil || !result.OK || result.Message != tc.message || calls != 1 || transports != 1 {
				t.Errorf("TestKey = %+v,%v with %d calls and %d transports", result, err, calls, transports)
			}
		})
	}
}

func TestShouldRespectRetryLimitsPerService(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, service     string
		retries, attempts int
	}{
		{"retry anthropic", "anthropic", 1, 2}, {"disable retries", "anthropic", 0, 1}, {"stop openai", "openai", 1, 1}, {"stop openrouter", "openrouter", 1, 1}, {"stop ollama", "ollama", 1, 1},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var attempts int
				setup := serviceSetup(tc.service, "a", func(*http.Request) (*http.Response, error) {
					attempts++
					response := serviceResponse(http.StatusTooManyRequests, "{}")
					response.Header.Set("Retry-After", "121")
					return response, nil
				})
				setup.Retries = tc.retries
				client := serviceClient(t, setup)

				result, err := client.TestKey(t.Context())

				if attempts != tc.attempts {
					t.Errorf("attempts = %d, want %d", attempts, tc.attempts)
				}
				if tc.service == "ollama" {
					if err != nil || result.OK || result.Message != "Ollama at "+localOrigin+" is limiting requests (HTTP 429). Try again later" {
						t.Errorf("Ollama rate limit = %+v,%v", result, err)
					}
					return
				}
				failure, ok := errors.AsType[*airequests.Error](err)
				if !ok || failure.Kind != airequests.RateLimit || failure.Status != 429 {
					t.Errorf("want rate limit 429, got %v", err)
				}
			})
		})
	}
}
