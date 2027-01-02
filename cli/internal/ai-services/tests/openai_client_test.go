package aiservicestests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
)

const (
	chatGolden  = providerFixtures + "Golden/Requests/"
	chatAnswer  = `{"choices":[{"message":{"content":"x"}}]}`
	chatFailure = `{"error":{"message":"failed"}}`
	chatEcho    = `{"error":{"message":"abcdefghijkl"}}`
	chatBearer  = "Bearer abcdefghijkl"
)

func chatPrompt(t *testing.T) aiservices.Prompt {
	t.Helper()
	return fixturePrompt(t, chatGolden+"openai-schema.json")
}

func chatPost(t *testing.T, setup aiservices.Setup, prompt aiservices.Prompt) []byte {
	t.Helper()
	var body []byte
	setup.Transport = func(bool) http.RoundTripper {
		return setupTransport(func(request *http.Request) (*http.Response, error) {
			if request.Method != http.MethodPost || request.Header.Get("Authorization") != chatBearer || request.Header.Get("Accept") != "application/json" || request.Header.Get("Content-Type") != "application/json" {
				t.Errorf("POST: %s %v", request.Method, request.Header)
			}
			root := "https://api.openai.com/v1"
			if setup.Settings.Provider == aiservices.OpenRouter {
				root = "https://openrouter.ai/api/v1"
			}
			if request.URL.String() != root+"/chat/completions" {
				t.Errorf("URL: %s", request.URL)
			}
			var err error
			body, err = io.ReadAll(request.Body)
			return serviceResponse(200, chatAnswer), err
		})
	}
	client := serviceClient(t, setup)

	_, err := client.Classify(t.Context(), prompt)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestShouldSendStrictChatRequests(t *testing.T) {
	t.Parallel()
	for service, id := range map[string]string{"openai": "gpt-5-mini", "openrouter": "vendor/model-one"} {
		t.Run("should send "+service, func(t *testing.T) {
			t.Parallel()
			prompt := chatPrompt(t)
			setup := serviceSetup(service, id, nil)
			setup.SupportsEffort = true

			body := chatPost(t, setup, prompt)
			second := chatPost(t, setup, prompt)

			if !bytes.Equal(body, second) || !bytes.Contains(body, prompt.Schema) || !bytes.Contains(body, []byte("<html> &")) || bytes.HasSuffix(body, []byte("\n")) {
				t.Errorf("unexpected wire bytes: %s", body)
			}
			var got, want bytes.Buffer
			if err := json.Compact(&got, body); err != nil {
				t.Fatal(err)
			}
			if err := json.Compact(&want, fixtureFile(t, chatGolden+service+".json")); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want.Bytes()) {
				t.Errorf("request %s, want %s", body, want.String())
			}
		})
	}
}

func TestShouldKeepCacheKeyWithoutEffort(t *testing.T) {
	t.Parallel()
	prompt := chatPrompt(t)
	prompt.User = "b"
	setup := serviceSetup("openai", "gpt-5-mini", nil)

	raw := chatPost(t, setup, prompt)

	body := string(raw)
	if strings.Contains(body, "reasoning_effort") || !strings.Contains(body, `"prompt_cache_key":"jobranger-7c75463af12f6c64"`) {
		t.Errorf("cache options: %s", body)
	}
}

func TestShouldUseSchemaTitle(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"Other", ""} {
		t.Run("should use title "+name, func(t *testing.T) {
			t.Parallel()
			prompt := chatPrompt(t)
			prompt.Schema = []byte(`{"title":"` + name + `"}`)
			setup := serviceSetup("openai", "gpt-x", nil)

			body := chatPost(t, setup, prompt)

			if !bytes.Contains(body, []byte(`"name":"`+name+`"`)) {
				t.Errorf("schema: %s", body)
			}
		})
	}
}

func TestShouldRejectMissingSchemaTitle(t *testing.T) {
	t.Parallel()
	for _, schema := range []string{"[]", "{}", `{"title":2}`} {
		t.Run("should reject schema "+schema, func(t *testing.T) {
			t.Parallel()
			client := serviceClient(t, serviceSetup("openai", "gpt-x", func(*http.Request) (*http.Response, error) {
				t.Fatal("sent invalid schema")
				return nil, io.ErrUnexpectedEOF
			}))
			prompt := aiservices.Prompt{Schema: []byte(schema)}

			got, err := client.Classify(t.Context(), prompt)

			if got != (aiservices.Reply{}) {
				t.Errorf("reply: %+v", got)
			}
			message := "invalid schema"
			if strings.HasSuffix(schema, "}") {
				message = "schema has no title"
			}
			checkServiceError(t, err, airequests.Error{Kind: airequests.BadRequest, Message: message})
		})
	}
}

func chatClient(t *testing.T, service string, status int, body string) aiservices.Client {
	t.Helper()
	return serviceClient(t, serviceSetup(service, "gpt-x", func(*http.Request) (*http.Response, error) {
		response := serviceResponse(status, body)
		if status == 429 && body == chatFailure {
			response.Header.Set("Retry-After", "12")
		}
		return response, nil
	}))
}

func checkChat(t *testing.T, service, body string, want aiservices.Reply) {
	t.Helper()
	client := chatClient(t, service, 200, body)
	prompt := chatPrompt(t)

	got, err := client.Classify(t.Context(), prompt)

	if want.Stop == 0 {
		checkServiceError(t, err, unreadableChat(service))
	} else if err != nil {
		t.Fatal(err)
	}
	usageMatches := got.Usage == want.Usage || got.Usage != nil && want.Usage != nil && *got.Usage == *want.Usage
	costMatches := got.ReportedCostUSD == want.ReportedCostUSD || got.ReportedCostUSD != nil && want.ReportedCostUSD != nil && got.ReportedCostUSD.Cmp(want.ReportedCostUSD) == 0
	if got.Text != want.Text || got.Stop != want.Stop || !usageMatches || !costMatches {
		t.Errorf("reply %+v usage %+v, want %+v usage %+v", got, got.Usage, want, want.Usage)
	}
}

func unreadableChat(service string) airequests.Error {
	label := "OpenAI"
	if service == "openrouter" {
		label = "OpenRouter"
	}
	return airequests.Error{Kind: airequests.Server, Message: label + " sent a reply jobranger could not read"}
}

func TestShouldReadSavedCompletions(t *testing.T) {
	t.Parallel()
	for service, cost := range map[string]*big.Rat{"openai": nil, "openrouter": big.NewRat(21, 5000)} {
		t.Run("should read "+service, func(t *testing.T) {
			t.Parallel()
			body := fixtureFile(t, "messages/fixtures/cli/providers/"+service+"_completion.json")

			checkChat(t, service, string(body), aiservices.Reply{Stop: aiservices.Done, Usage: &aiservices.Usage{Input: 500, CacheRead: 2500, Output: 400}, ReportedCostUSD: cost})
		})
	}
}

func TestShouldReadFirstAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, choice, text string
		stop               aiservices.Stop
	}{
		{"first", `{"message":{"content":"x"}}`, "x", aiservices.Done},
		{"empty", `{"message":{}}`, "", aiservices.Done},
		{"refusal", `{"message":{"content":null,"refusal":"no"}}`, "no", aiservices.Refusal},
		{"empty content", `{"message":{"content":"","refusal":"no"}}`, "", aiservices.Refusal},
		{"empty refusal", `{"message":{"content":"x","refusal":""},"finish_reason":"length"}`, "x", aiservices.Refusal},
	} {
		t.Run("should read "+tc.name, func(t *testing.T) {
			t.Parallel()

			checkChat(t, "openai", `{"choices":[`+tc.choice+`,{"message":{"content":"y"}}]}`, aiservices.Reply{Text: tc.text, Stop: tc.stop})
		})
	}
}

func TestShouldReportWhyGenerationStopped(t *testing.T) {
	t.Parallel()
	for reason, stop := range map[string]aiservices.Stop{`"length"`: aiservices.Truncated, `"content_filter"`: aiservices.Refusal, `"tool_calls"`: aiservices.Done, `"LENGTH"`: aiservices.Done, "null": aiservices.Done, `"stop"`: aiservices.Done, `"error"`: 0} {
		t.Run("should read "+reason, func(t *testing.T) {
			t.Parallel()
			body := `{"choices":[{"message":{"content":"x"},"finish_reason":` + reason + `}]}`
			if stop == 0 {

				checkChat(t, "openai", body, aiservices.Reply{})

				checkChat(t, "openai", strings.Replace(body, `"content"`, `"refusal":"no","content"`, 1), aiservices.Reply{})
				return
			}

			checkChat(t, "openai", body, aiservices.Reply{Text: "x", Stop: stop})
		})
	}
}

func TestShouldRejectMalformedCompletions(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"text": "hello", "extra": chatAnswer + "{}", "missing": "{}", "case": `{"Choices":[{"message":{}}]}`,
		"null": `{"choices":null}`, "empty": `{"choices":[]}`, "scalar": `{"choices":[1,{"message":{}}]}`, "absent message": `{"choices":[{}]}`,
		"null message": `{"choices":[{"message":null}]}`, "array": `{"choices":[{"message":[]}]}`,
		"content": `{"choices":[{"message":{"content":1}}]}`, "refusal": `{"choices":[{"message":{"refusal":false}}]}`, "reason": `{"choices":[{"message":{},"finish_reason":{}}]}`,
	} {
		t.Run("should reject "+name, func(t *testing.T) {
			t.Parallel()

			checkChat(t, "openai", body, aiservices.Reply{})
		})
	}
}

func withChatUsage(usage string) string {
	return strings.TrimSuffix(chatAnswer, "}") + `,"usage":` + usage + "}"
}

const chatCounts = `{"prompt_tokens":2,"completion_tokens":1`

func TestShouldCountUncachedTokens(t *testing.T) {
	t.Parallel()
	t.Run("should read maximum input", func(t *testing.T) {
		t.Parallel()
		usage := fmt.Sprintf(`{"prompt_tokens":%d,"completion_tokens":1}`, maxTokenCount)

		checkChat(t, "openai", withChatUsage(usage), aiservices.Reply{Text: "x", Stop: aiservices.Done, Usage: &aiservices.Usage{Input: maxTokenCount, Output: 1}})
	})
	for _, tc := range []struct {
		name, usage string
		cached      int64
	}{
		{"null", "null", 0},
		{"absent", chatCounts + "}", 0},
		{"null details", chatCounts + `,"prompt_tokens_details":null}`, 0},
		{"empty", chatCounts + `,"prompt_tokens_details":{}}`, 0},
		{"null cache", chatCounts + `,"prompt_tokens_details":{"cached_tokens":null}}`, 0},
		{"all", chatCounts + `,"prompt_tokens_details":{"cached_tokens":2},"cache_write_tokens":1}`, 2},
	} {
		t.Run("should count "+tc.name, func(t *testing.T) {
			t.Parallel()
			want := aiservices.Reply{Text: "x", Stop: aiservices.Done}
			if tc.usage != "null" {
				want.Usage = &aiservices.Usage{Input: 2 - tc.cached, CacheRead: tc.cached, Output: 1}
			}

			checkChat(t, "openai", withChatUsage(tc.usage), want)
		})
	}
}

func TestShouldRejectInvalidUsage(t *testing.T) {
	t.Parallel()
	base := chatCounts + `,"prompt_tokens_details":{"cached_tokens":1}}`
	cases := map[string]string{"array": "[]", "no input": strings.Replace(base, `"prompt_tokens":2,`, "", 1), "no output": strings.Replace(base, `"completion_tokens":1,`, "", 1), "details": strings.Replace(base, `{"cached_tokens":1}`, "true", 1)}
	cases["excess input"] = fmt.Sprintf(`{"prompt_tokens":%d,"completion_tokens":1}`, maxTokenCount+1)
	for _, raw := range []string{"null", `"many"`, "1.0", "1e0", "9223372036854775808", "-1"} {
		cases["input "+raw] = strings.Replace(base, ":2", ":"+raw, 1)
		cases["output "+raw] = strings.Replace(base, ":1", ":"+raw, 1)
	}
	for _, raw := range []string{`"1"`, "-1", "3"} {
		cases["cached "+raw] = strings.Replace(base, `"cached_tokens":1`, `"cached_tokens":`+raw, 1)
	}
	for name, usage := range cases {
		t.Run("should reject "+name, func(t *testing.T) {
			t.Parallel()

			checkChat(t, "openai", withChatUsage(usage), aiservices.Reply{})
		})
	}
}

func TestShouldReadRouterCharges(t *testing.T) {
	t.Parallel()
	tiny, ok := new(big.Rat).SetString("2e-28")
	if !ok {
		t.Fatal("invalid charge fixture")
	}
	for raw, cost := range map[string]*big.Rat{
		"": nil, "null": nil, `"1"`: nil, "1e999999999": nil, "79228162514264337593543950335.5": nil,
		"0": new(big.Rat), "-0": new(big.Rat), "1e-999999999": new(big.Rat), "-1e-999999999": new(big.Rat), "5e-29": new(big.Rat), "15e-29": tiny, "0.012": big.NewRat(3, 250), "-1": nil, "1": nil,
	} {
		t.Run("should read cost "+raw, func(t *testing.T) {
			t.Parallel()
			service := "openrouter"
			if raw == "1" {
				service = "openai"
			}
			usage := chatCounts
			if raw != "" {
				usage += `,"cost":` + raw
			}
			want := aiservices.Reply{Text: "x", Stop: aiservices.Done, Usage: &aiservices.Usage{Input: 2, Output: 1}, ReportedCostUSD: cost}
			if raw == "-1" {
				want = aiservices.Reply{}
			}

			checkChat(t, service, withChatUsage(usage+"}"), want)
		})
	}
}

func TestShouldReportRouterErrors(t *testing.T) {
	t.Parallel()
	const body = `{"error":{"message":"No  route"}}`
	for name, tc := range map[string]struct{ body, message string }{
		"detail": {body, "HTTP 200: No route"}, "key": {chatEcho, "HTTP 200"}, "null": {`{"choices":null,"error":{"message":"No  route"}}`, "HTTP 200: No route"},
	} {
		t.Run("should report router error for "+name, func(t *testing.T) {
			t.Parallel()
			client := chatClient(t, "openrouter", 200, tc.body)
			prompt := chatPrompt(t)

			got, err := client.Classify(t.Context(), prompt)

			if got != (aiservices.Reply{}) {
				t.Errorf("reply: %+v", got)
			}
			checkServiceError(t, err, airequests.Error{Kind: airequests.Server, Status: 200, Message: tc.message})
		})
	}

	checkChat(t, "openrouter", body[:len(body)-1]+","+chatAnswer[1:], aiservices.Reply{Text: "x", Stop: aiservices.Done})

	checkChat(t, "openai", body, aiservices.Reply{})
}

func TestShouldReturnChatStatusErrors(t *testing.T) {
	t.Parallel()
	const retryDelay = 12 * time.Second
	for _, tc := range []struct {
		service string
		want    airequests.Error
	}{
		{"openai", airequests.Error{Kind: airequests.Server, Status: http.StatusMultipleChoices, Message: "HTTP 300: failed"}},
		{"openai", airequests.Error{Kind: airequests.Server, Status: 529, Message: "HTTP 529: failed"}},
		{"openrouter", airequests.Error{Kind: airequests.RateLimit, Status: http.StatusTooManyRequests, Message: "HTTP 429: failed", RetryAfter: retryDelay}},
	} {
		t.Run(fmt.Sprintf("should return %s %d", tc.service, tc.want.Status), func(t *testing.T) {
			t.Parallel()
			client := chatClient(t, tc.service, tc.want.Status, chatFailure)
			prompt := chatPrompt(t)

			got, err := client.Classify(t.Context(), prompt)

			if got != (aiservices.Reply{}) {
				t.Errorf("reply: %+v", got)
			}

			checkServiceError(t, err, tc.want)
		})
	}
}

func TestShouldTestKeysAtServiceAddress(t *testing.T) {
	t.Parallel()
	for service, tc := range map[string]struct{ url, body string }{
		"openai":     {"https://api.openai.com/v1/models/a%2Fb%3Ac%20%2B", `{"id":""}`},
		"openrouter": {"https://openrouter.ai/api/v1/key", `{"data":{}}`},
	} {
		t.Run("should check "+service, func(t *testing.T) {
			t.Parallel()
			client := serviceClient(t, serviceSetup(service, "a/b:c +", func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.String() != tc.url || r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != chatBearer || r.Header.Get("Content-Type") != "" || r.Body != nil {
					t.Errorf("key request: %+v", r)
				}
				return serviceResponse(200, tc.body), nil
			}))

			got, err := client.TestKey(t.Context())

			if err != nil || got != (aiservices.KeyResult{OK: true, Message: "Key works"}) {
				t.Errorf("key: %+v, %v", got, err)
			}
		})
	}
}

func TestShouldRejectUnreadableKeyReplies(t *testing.T) {
	t.Parallel()
	for service, bodies := range map[string][]string{
		"openai":     {"{}", "hello", `{"id":null}`, `{"id":5}`, `{"ID":"x"}`},
		"openrouter": {"{}", "hello", `{"data":null}`, `{"data":"x"}`, `{"data":[]}`},
	} {
		for _, body := range bodies {
			t.Run("should reject "+service+" "+body, func(t *testing.T) {
				t.Parallel()
				client := chatClient(t, service, 200, body)

				got, err := client.TestKey(t.Context())

				if got != (aiservices.KeyResult{}) {
					t.Errorf("key: %+v", got)
				}
				checkServiceError(t, err, unreadableChat(service))
			})
		}
	}
}

func TestShouldExplainRejectedKeys(t *testing.T) {
	t.Parallel()
	const refused = "OpenAI refused the key check. Check the key and its workspace or project settings"
	const detail = refused + ". OpenAI said: failed"
	for _, tc := range []struct {
		service       string
		status        int
		body, message string
	}{
		{"openai", 401, chatFailure, "OpenAI rejected the key"},
		{"openai", 403, chatFailure, "OpenAI rejected the key"},
		{"openai", 404, chatFailure, "OpenAI has no model named gpt-x"},
		{"openai", 400, chatFailure, detail},
		{"openai", 413, chatFailure, detail},
		{"openai", 422, chatFailure, detail},
		{"openai", 400, chatEcho, refused},
		{"openrouter", 401, chatFailure, "OpenRouter rejected the key"},
	} {
		t.Run(fmt.Sprintf("should explain %s %d %s", tc.service, tc.status, tc.message), func(t *testing.T) {
			t.Parallel()
			client := chatClient(t, tc.service, tc.status, tc.body)

			got, err := client.TestKey(t.Context())

			if err != nil || got != (aiservices.KeyResult{Message: tc.message}) {
				t.Errorf("key: %+v, %v; want %s", got, err, tc.message)
			}
		})
	}
}

func TestShouldKeepSendFailures(t *testing.T) {
	t.Parallel()
	for _, operation := range []string{"classify", "key"} {
		for _, failure := range []string{"connection", "canceled"} {
			t.Run("should keep "+operation+" "+failure, func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if failure == "canceled" {
					cancel()
				}
				client := serviceClient(t, serviceSetup("openai", "gpt-x", func(*http.Request) (*http.Response, error) {
					if failure == "canceled" {
						t.Error("sent after cancellation")
					}
					return nil, io.ErrUnexpectedEOF
				}))
				var err error
				if operation == "key" {
					var got aiservices.KeyResult

					got, err = client.TestKey(ctx)

					if got != (aiservices.KeyResult{}) {
						t.Errorf("key: %+v", got)
					}
				} else {
					var got aiservices.Reply

					got, err = client.Classify(ctx, chatPrompt(t))

					if got != (aiservices.Reply{}) {
						t.Errorf("reply: %+v", got)
					}
				}
				if failure == "canceled" {
					if !errors.Is(err, context.Canceled) {
						t.Errorf("cancellation: %v", err)
					}
					return
				}
				checkServiceError(t, err, airequests.Error{Kind: airequests.Connection, Message: "Connection error."})
			})
		}
	}
}
