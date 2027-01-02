package aiservicestests

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	anthropicList = "https://api.anthropic.com/v1/models"
	routerList    = "https://openrouter.ai/api/v1/models?supported_parameters=structured_outputs"
	emptyList     = `{"data":[]}`
)

type listPage struct {
	url    string
	status int
	body   string
}

func listSetup(t *testing.T, service string, pages ...listPage) aiservices.Setup {
	t.Helper()
	var sent int
	var auth string
	switch service {
	case "anthropic", "openai":
		auth = "Bearer abcdefghijkl"
	case "ollama":
		auth = "Basic dXNlcjpwYXNz"
	}
	send := setupTransport(func(request *http.Request) (*http.Response, error) {
		if sent >= len(pages) {
			t.Fatalf("unexpected request %d", sent+1)
		}
		page := pages[sent]
		sent++
		if request.Method != http.MethodGet || request.Body != nil || request.URL.String() != page.url {
			t.Errorf("request = %s %s body %v, want GET %s without body", request.Method, request.URL, request.Body, page.url)
		}
		if _, exists := request.Header["X-Api-Key"]; request.Header.Get("Authorization") != auth || exists {
			t.Errorf("unexpected authorization for %s", service)
		}
		if request.Header.Values("Accept") != nil {
			t.Errorf("unexpected Accept on list page %d", sent)
		}
		if service == "anthropic" && request.Header.Get("Anthropic-Version") != "2026-10-21" {
			t.Error("wrong Anthropic version")
		}
		response := serviceResponse(page.status, page.body)
		response.Header.Set("Retry-After", "7")
		response.Header.Set("X-Should-Retry", "true")
		return response, nil
	})
	t.Cleanup(func() {
		if sent != len(pages) {
			t.Errorf("requests = %d, want %d", sent, len(pages))
		}
	})
	return listTransportSetup(t, service, send)
}

func listTransportSetup(t *testing.T, service string, send setupTransport) aiservices.Setup {
	t.Helper()
	setup := serviceSetup(service, "", send)
	setup.Settings.Model = nil
	setup.Settings.OllamaURL = "http://user:pass@box:11434/v1/"
	setup.Retries = 4
	setup.Transport = func(proxy bool) http.RoundTripper {
		if proxy != (service != "ollama") {
			t.Errorf("proxy = %t for %s", proxy, service)
		}
		return send
	}
	if service == "openrouter" || service == "ollama" {
		setup.Key = func(string) (string, bool) { t.Fatal("unexpected key lookup"); return "", false }
	}
	return setup
}

func checkList(t *testing.T, got []aiservices.Listed, err error, want ...aiservices.Listed) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("choices = %+v, want %+v", got, want)
	}
	for i, row := range want {
		actual := got[i]
		if actual.ID != row.ID || actual.Name != row.Name || actual.Batch != row.Batch || !sameListPrice(actual.InputPerMtok, row.InputPerMtok) || !sameListPrice(actual.OutputPerMtok, row.OutputPerMtok) {
			t.Errorf("choice %d = %+v, want %+v", i, actual, row)
		}
	}
}

func sameListPrice(left, right *big.Rat) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Cmp(right) == 0
}

func checkListFailure(t *testing.T, got []aiservices.Listed, err error, want airequests.Error) {
	t.Helper()
	if got != nil {
		t.Errorf("returned %d models, want nil", len(got))
	}
	checkServiceError(t, err, want)
}

func TestShouldListActiveAnthropicChoices(t *testing.T) {
	t.Parallel()
	setup := listSetup(t, "anthropic", listPage{anthropicList, 200, `{"data":[{"id":"x","display_name":"X"},{"id":"d","display_name":"D","lifecycle":"deprecated"}],"has_more":true,"last_id":"a/b"}`},
		listPage{anthropicList + "?after_id=a%2Fb", 200, `{"data":[{"id":"claude-haiku-5-5","display_name":"H","lifecycle":"active"},{"id":"y","display_name":"Y","lifecycle":null}]}`})

	got, err := aiservices.List(t.Context(), setup)

	checkList(t, got, err, aiservices.Listed{ID: "claude-haiku-5-5", Name: "H", InputPerMtok: big.NewRat(1, 10), OutputPerMtok: big.NewRat(1, 2), Batch: true}, aiservices.Listed{ID: "x", Name: "X", Batch: true}, aiservices.Listed{ID: "y", Name: "Y", Batch: true})
}

func TestShouldStopAtLastAnthropicPage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		next       bool
	}{
		{"stop paging for false flag", `{"data":[],"has_more":false,"last_id":"a"}`, false},
		{"stop paging without a final id", `{"data":[],"has_more":false}`, false},
		{"stop paging for missing id", `{"data":[],"has_more":true}`, false},
		{"stop paging for null id", `{"data":[],"has_more":true,"last_id":null}`, false},
		{"stop paging for missing flag", `{"data":[],"last_id":"a"}`, false},
		{"continue paging for empty id", `{"data":[],"has_more":true,"last_id":""}`, true},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()
			pages := []listPage{{anthropicList, 200, tc.body}}
			if tc.next {
				pages = append(pages, listPage{anthropicList + "?after_id=", 200, emptyList})
			}
			setup := listSetup(t, "anthropic", pages...)

			got, err := aiservices.List(t.Context(), setup)

			checkList(t, got, err)
		})
	}
}

func TestShouldLimitAnthropicPages(t *testing.T) {
	t.Parallel()
	const maxPages = 100
	pages := make([]listPage, maxPages)
	want := make([]aiservices.Listed, len(pages))
	for i := range pages {
		pages[i] = listPage{fmt.Sprintf("%s?after_id=%d%%20%%2B", anthropicList, i), 200, fmt.Sprintf(`{"data":[{"id":"x","display_name":"X"}],"has_more":true,"last_id":"%d +"}`, i+1)}
		want[i] = aiservices.Listed{ID: "x", Name: "X", Batch: true}
	}
	pages[0].url = anthropicList
	setup := listSetup(t, "anthropic", pages...)

	got, err := aiservices.List(t.Context(), setup)

	checkList(t, got, err, want...)
}

func TestShouldRejectRepeatedAnthropicCursor(t *testing.T) {
	t.Parallel()
	const page = `{"data":[{"id":"x","display_name":"X"}],"has_more":true,"last_id":"x"}`
	for _, tc := range []struct{ name, body string }{
		{"should reject a repeated cursor before the last page", page},
		{"should reject a repeated cursor on the last page", `{"data":[{"id":"x","display_name":"X"}],"has_more":false,"last_id":"x"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			setup := listSetup(t, "anthropic", listPage{anthropicList, http.StatusOK, page}, listPage{anthropicList + "?after_id=x", http.StatusOK, tc.body})

			got, err := aiservices.List(t.Context(), setup)

			checkListFailure(t, got, err, airequests.Error{Kind: airequests.Server, Message: "Anthropic sent a reply jobranger could not read"})
		})
	}
}

func TestShouldLimitListedModels(t *testing.T) {
	t.Parallel()
	const maxModels = 10_000
	t.Run("should reject 10001 filtered openai models", func(t *testing.T) {
		t.Parallel()
		const excluded = `{"id":"audio-only"}`
		body := `{"data":[` + strings.Repeat(excluded+",", maxModels) + excluded + `]}`
		setup := listSetup(t, "openai", listPage{"https://api.openai.com/v1/models", http.StatusOK, body})

		got, err := aiservices.List(t.Context(), setup)

		checkListFailure(t, got, err, airequests.Error{Kind: airequests.Server, Message: "OpenAI sent a reply jobranger could not read"})
	})
	for _, tc := range []struct {
		service, url, collection, field, unreadable string
	}{
		{"openrouter", routerList, "data", "id", "OpenRouter sent a model list jobranger could not read"},
		{"ollama", "http://box:11434/api/tags", "models", "name", "http://box:11434 answered, but not with an Ollama model list. Check ollama_url"},
	} {
		models := make([]string, maxModels+1)
		for i := range models {
			models[i] = fmt.Sprintf(`{"%s":"model-%d"}`, tc.field, i)
		}
		page := func(count int) listPage {
			body := fmt.Sprintf(`{"%s":[%s]}`, tc.collection, strings.Join(models[:count], ","))
			return listPage{tc.url, http.StatusOK, body}
		}
		t.Run("should return 10000 "+tc.service+" models", func(t *testing.T) {
			t.Parallel()
			setup := listSetup(t, tc.service, page(maxModels))

			got, err := aiservices.List(t.Context(), setup)

			if err != nil || len(got) != maxModels || got[maxModels-1].ID != "model-9999" {
				t.Errorf("models = %d, error = %v, want all %d through model-9999", len(got), err, maxModels)
			}
		})
		t.Run("should reject 10001 "+tc.service+" models", func(t *testing.T) {
			t.Parallel()
			setup := listSetup(t, tc.service, page(maxModels+1))

			got, err := aiservices.List(t.Context(), setup)

			checkListFailure(t, got, err, airequests.Error{Kind: airequests.Server, Message: tc.unreadable})
		})
	}
}

func TestShouldListChatChoices(t *testing.T) {
	t.Parallel()
	setup := listSetup(t, "openai", listPage{"https://api.openai.com/v1/models", 200, `{"has_more":true,"data":[{"id":"gpt-5.5"},{"id":"o1"},{"id":"GPT-a"},{"id":"gpt-Audio"},{"id":"gpt-pro","shutdown_date":"2026-01-01"},{"id":"gpt-audio-x"},{"id":"gpt-realtime-x"},{"id":"gpt-transcribe-x"},{"id":"gpt-tts-x"},{"id":"gpt-image-x"},{"id":"gpt-search-x"}]}`})
	setup.Settings.Price = &config.Price{InputPerMtok: big.NewRat(4, 1), OutputPerMtok: big.NewRat(12, 1)}

	got, err := aiservices.List(t.Context(), setup)

	checkList(t, got, err, aiservices.Listed{ID: "gpt-5.5", Name: "gpt-5.5", InputPerMtok: big.NewRat(5, 1), OutputPerMtok: big.NewRat(30, 1), Batch: true}, aiservices.Listed{ID: "gpt-Audio", Name: "gpt-Audio", Batch: true}, aiservices.Listed{ID: "gpt-pro", Name: "gpt-pro", Batch: true})
}

func routerSetup(t *testing.T, body string) aiservices.Setup {
	t.Helper()
	return listSetup(t, "openrouter", listPage{routerList, 200, body})
}

func TestShouldListPublicChoicesWithoutKeys(t *testing.T) {
	t.Parallel()
	setup := routerSetup(t, `{"data":[5,{},{"id":""},{"id":2},{"id":"a","name":4},{"id":"b","name":null},{"id":"c","name":""},{"id":"d","name":"D"},{"id":"a","pricing":{"prompt":"0.000001","completion":0.000005}}]}`)

	got, err := aiservices.List(t.Context(), setup)

	checkList(t, got, err, aiservices.Listed{ID: "a", Name: "a", InputPerMtok: big.NewRat(1, 1), OutputPerMtok: big.NewRat(5, 1)}, aiservices.Listed{ID: "b", Name: "b"}, aiservices.Listed{ID: "c", Name: "c"}, aiservices.Listed{ID: "d", Name: "D"})
}

func TestShouldKeepServiceOrderForEqualPrices(t *testing.T) {
	t.Parallel()
	setup := routerSetup(t, `{"data":[{"id":"1"},{"id":"2","pricing":{"prompt":2e-6,"completion":0.000009}},{"id":"3","pricing":{"prompt":1e-6,"completion":0}},{"id":"4","pricing":{"prompt":2e-6,"completion":0}}]}`)

	got, err := aiservices.List(t.Context(), setup)

	checkList(t, got, err, aiservices.Listed{ID: "3", Name: "3", InputPerMtok: big.NewRat(1, 1), OutputPerMtok: new(big.Rat)}, aiservices.Listed{ID: "2", Name: "2", InputPerMtok: big.NewRat(2, 1), OutputPerMtok: big.NewRat(9, 1)}, aiservices.Listed{ID: "4", Name: "4", InputPerMtok: big.NewRat(2, 1), OutputPerMtok: new(big.Rat)}, aiservices.Listed{ID: "1", Name: "1"})
}

func TestShouldRoundRouterPricesToEven(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, prompt, completion string
		input, output            *big.Rat
	}{
		{"bounds", "0", "1", new(big.Rat), big.NewRat(1000000, 1)},
		{"signed text", `" +.5e-6 "`, "1.5e-6", big.NewRat(1, 2), big.NewRat(3, 2)},
		{"ties", "5e-13", "1.5e-12", new(big.Rat), big.NewRat(2, 1000000)},
		{"tiny rates", `"0.0000000123456789"`, "1e-999999999", big.NewRat(12346, 1000000), new(big.Rat)},
		{"rounded bounds", `"1.00000000000000000000000000001"`, `"-1e-29"`, big.NewRat(1000000, 1), new(big.Rat)},
	} {
		t.Run("should round "+tc.name, func(t *testing.T) {
			t.Parallel()
			body := fmt.Sprintf(`{"data":[{"id":"a","pricing":{"prompt":%s,"completion":%s}}]}`, tc.prompt, tc.completion)
			setup := routerSetup(t, body)

			got, err := aiservices.List(t.Context(), setup)

			checkList(t, got, err, aiservices.Listed{ID: "a", Name: "a", InputPerMtok: tc.input, OutputPerMtok: tc.output})
		})
	}
}

func TestShouldDropBothPricesForOneInvalidRate(t *testing.T) {
	t.Parallel()
	rows := map[string]string{"missing pricing": "", "numeric pricing": `,"pricing":7`}
	for _, field := range []string{"prompt", "completion"} {
		other := "prompt"
		if field == "prompt" {
			other = "completion"
		}
		for _, value := range []string{"", "null", "true", "-1", "1.000001", "1.00000000000000000000000000009", "1.000000000000000000000000000051", `"NaN"`, `"inf"`, `"1/3"`, `"1e25"`, `"1e999999999"`} {
			pricing := fmt.Sprintf(`,"pricing":{"%s":0.000001`, other)
			if value != "" {
				pricing += fmt.Sprintf(`,"%s":%s`, field, value)
			}
			rows[field+" "+value] = pricing + "}"
		}
	}
	for name, pricing := range rows {
		t.Run("should drop prices for "+name, func(t *testing.T) {
			t.Parallel()
			setup := routerSetup(t, `{"data":[{"id":"a"`+pricing+`}]}`)

			got, err := aiservices.List(t.Context(), setup)

			checkList(t, got, err, aiservices.Listed{ID: "a", Name: "a"})
		})
	}
}

func TestShouldListFreeOllamaTags(t *testing.T) {
	t.Parallel()
	setup := listSetup(t, "ollama", listPage{"http://box:11434/api/tags", 200, `{"models":[{"name":"a"},{"name":"b"}]}`})

	got, err := aiservices.List(t.Context(), setup)

	checkList(t, got, err, aiservices.Listed{ID: "a", Name: "a", InputPerMtok: new(big.Rat), OutputPerMtok: new(big.Rat)}, aiservices.Listed{ID: "b", Name: "b", InputPerMtok: new(big.Rat), OutputPerMtok: new(big.Rat)})
}

func TestShouldRejectInvalidListSettings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		service, name, key, message string
		kind                        airequests.Kind
	}{
		{"other", "unknown provider", "", "provider has no model list", 0},
		{"ollama", "invalid host", "", "ollama_url is not an http or https URL with a host, or has an unescaped @ outside the login", airequests.Connection},
		{"anthropic", "blank key", "   ", "no API key saved for Anthropic", airequests.Auth},
		{"openai", "missing key", "", "no API key saved for OpenAI", airequests.Auth},
		{"openai", "invalid key", "abcdefghijké", "OpenAI API key must be printable ASCII", airequests.Auth},
	} {
		t.Run("should reject "+tc.service+" "+tc.name, func(t *testing.T) {
			t.Parallel()
			setup := listSetup(t, tc.service)
			setup.Settings.OllamaURL = "http://[::1"
			setup.Key = func(string) (string, bool) { return tc.key, tc.key != "" }

			got, err := aiservices.List(t.Context(), setup)

			if tc.kind != 0 {
				checkListFailure(t, got, err, airequests.Error{Kind: tc.kind, Message: tc.message})
				return
			}
			if got != nil {
				t.Errorf("unexpected choices %+v", got)
			}
			checkSetupError(t, err, tc.message)
		})
	}
}

type listService struct{ id, url, unreadable, publicTarget, offline, timeout string }

func listServices() []listService {
	return []listService{
		{"anthropic", anthropicList, "Anthropic sent a reply jobranger could not read", "", "Connection error.", "Request timed out or interrupted. This could be due to a network timeout, dropped connection, or request cancellation. See https://docs.anthropic.com/en/api/errors#long-requests for more details."},
		{"openai", "https://api.openai.com/v1/models", "OpenAI sent a reply jobranger could not read", "", "Connection error.", "Request timed out."},
		{"openrouter", routerList, "OpenRouter sent a model list jobranger could not read", "OpenRouter at https://openrouter.ai/api/v1", "Could not reach OpenRouter at https://openrouter.ai/api/v1", "Could not reach OpenRouter at https://openrouter.ai/api/v1"},
		{"ollama", "http://box:11434/api/tags", "http://box:11434 answered, but not with an Ollama model list. Check ollama_url", "Ollama at http://box:11434", "No Ollama answered at http://box:11434. Start it with: ollama serve", "No Ollama answered at http://box:11434. Start it with: ollama serve"},
	}
}

func brokenLists(service string) []string {
	rows := []string{"{", "{}"}
	if service == "ollama" {
		return append(rows, `{"Models":[]}`, `{"models":null}`, `{"models":{}}`, `{"models":[{}]}`, `{"models":[{"name":null}]}`, `{"models":[{"name":5}]}`, `{"models":[5]}`)
	}
	rows = append(rows, `{"Data":[]}`, `{"data":null}`, `{"data":{}}`)
	if service == "openrouter" {
		return rows
	}
	rows = append(rows, `{"data":[5]}`, `{"data":[{"id":null}]}`, `{"data":[{"id":5}]}`)
	if service == "anthropic" {
		rows = append(rows, `{"data":[{"id":"x","lifecycle":"deprecated"}]}`, `{"data":[{"id":"x","display_name":"X","lifecycle":1}]}`, `{"data":[],"has_more":1}`, `{"data":[],"has_more":false,"last_id":1}`)
	}
	return rows
}

func TestShouldRejectBrokenLists(t *testing.T) {
	t.Parallel()
	for _, service := range listServices() {
		for _, body := range brokenLists(service.id) {
			t.Run("should reject "+service.id+" "+body, func(t *testing.T) {
				t.Parallel()
				setup := listSetup(t, service.id, listPage{service.url, 200, body})

				got, err := aiservices.List(t.Context(), setup)

				checkListFailure(t, got, err, airequests.Error{Kind: airequests.Server, Message: service.unreadable})
			})
		}
	}
}

func TestShouldDiscardEarlierPagesOnFailure(t *testing.T) {
	t.Parallel()
	setup := listSetup(t, "anthropic", listPage{anthropicList, 200, `{"data":[{"id":"x","display_name":"X"}],"has_more":true,"last_id":"a"}`}, listPage{anthropicList + "?after_id=a", 503, ""})

	got, err := aiservices.List(t.Context(), setup)

	checkListFailure(t, got, err, airequests.Error{Kind: airequests.Server, Status: 503, Message: "HTTP 503"})
}

func TestShouldStopOnListStatus(t *testing.T) {
	t.Parallel()
	for _, service := range listServices() {
		for _, tc := range []struct {
			status int
			kind   airequests.Kind
			wait   time.Duration
		}{
			{503, airequests.Server, 0}, {401, airequests.Auth, 0}, {403, airequests.Auth, 0}, {429, airequests.RateLimit, 7 * time.Second}, {404, airequests.NotFound, 0}, {529, airequests.Server, 0},
		} {
			t.Run(fmt.Sprintf("should stop for %s %d", service.id, tc.status), func(t *testing.T) {
				t.Parallel()
				want := airequests.Error{Kind: tc.kind, RetryAfter: tc.wait, Status: tc.status, Message: fmt.Sprintf("HTTP %d", tc.status)}
				if tc.status == 529 && service.id == "anthropic" {
					want.Kind = airequests.Overloaded
					want.RetryAfter = 7 * time.Second
				}
				if service.publicTarget != "" && tc.kind != airequests.Auth {
					want.Message = service.publicTarget + " answered " + want.Message
				}
				setup := listSetup(t, service.id, listPage{service.url, tc.status, `{"message":"abcdefghijkl"}`})

				got, err := aiservices.List(t.Context(), setup)

				checkListFailure(t, got, err, want)
			})
		}
	}
	t.Run("should retain safe openai detail", func(t *testing.T) {
		t.Parallel()
		setup := listSetup(t, "openai", listPage{"https://api.openai.com/v1/models", 503, `{"message":"quota exceeded"}`})

		got, err := aiservices.List(t.Context(), setup)

		checkListFailure(t, got, err, airequests.Error{Kind: airequests.Server, Status: 503, Message: "HTTP 503: quota exceeded"})
	})
}

func TestShouldReportListConnectionFailures(t *testing.T) {
	t.Parallel()
	for _, service := range listServices() {
		for _, tc := range []struct{ name, message string }{{"offline", service.offline}, {"timeout", service.timeout}} {
			t.Run("should report "+service.id+" "+tc.name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					var sent int
					setup := listTransportSetup(t, service.id, func(request *http.Request) (*http.Response, error) {
						sent++
						if sent > 1 || request.Method != http.MethodGet || request.Body != nil || request.URL.String() != service.url {
							t.Fatalf("unexpected request %d: %s %s", sent, request.Method, request.URL)
						}
						if tc.name == "timeout" {
							<-request.Context().Done()
							return nil, request.Context().Err()
						}
						return nil, errors.New("offline")
					})

					got, err := aiservices.List(t.Context(), setup)

					checkListFailure(t, got, err, airequests.Error{Kind: airequests.Connection, Message: tc.message})
					if sent != 1 {
						t.Errorf("attempts = %d, want 1", sent)
					}
				})
			})
		}
	}
}

func TestShouldReturnCancellationFromList(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var sent int
	setup := listTransportSetup(t, "openrouter", func(request *http.Request) (*http.Response, error) {
		sent++
		if request.Method != http.MethodGet || request.Body != nil || request.URL.String() != routerList {
			t.Errorf("unexpected request %s %s", request.Method, request.URL)
		}
		cancel()
		return nil, context.Canceled
	})

	got, err := aiservices.List(ctx, setup)

	if got != nil || sent != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("list = %+v, %v after %d sends, want nil, canceled after one", got, err, sent)
	}
}
