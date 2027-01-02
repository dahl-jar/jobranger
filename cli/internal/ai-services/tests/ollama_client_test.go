package aiservicestests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
)

const (
	ollamaAnswer = `{"message":{"content":"A"}}`
	smallModel   = `{"model_info":{"general.architecture":"x","x.context_length":1024}}`
)

func ollamaPrompt() aiservices.Prompt {
	return aiservices.Prompt{System: "s", User: "u", Schema: []byte("{}")}
}

func checkOllamaAnswer(t *testing.T, client aiservices.Client, prompt aiservices.Prompt, want aiservices.Reply) {
	t.Helper()

	got, err := client.Classify(t.Context(), prompt)

	if err != nil || got.Text != want.Text || got.Stop != want.Stop || got.ReportedCostUSD != nil || (got.Usage == nil) != (want.Usage == nil) || got.Usage != nil && *got.Usage != *want.Usage {
		t.Errorf("reply = %+v usage %+v err %v, want %+v usage %+v", got, got.Usage, err, want, want.Usage)
	}
}

func ollamaChat(t *testing.T, status int, body string) aiservices.Client {
	t.Helper()
	return serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/api/show" {
			return serviceResponse(200, "{}"), nil
		}
		if status == 0 {
			return nil, io.EOF
		}
		response := serviceResponse(status, body)
		response.Header.Set("Retry-After", "3")
		return response, nil
	}))
}

func checkOllamaError(t *testing.T, client aiservices.Client, prompt aiservices.Prompt, want airequests.Error) {
	t.Helper()

	reply, err := client.Classify(t.Context(), prompt)

	if reply != (aiservices.Reply{}) {
		t.Errorf("reply = %+v, want none", reply)
	}
	checkServiceError(t, err, want)
}

func TestShouldShareOllamaContextLookup(t *testing.T) {
	t.Parallel()
	const callers = 2
	var shows atomic.Int32
	entered := make(chan struct{}, callers)
	release := make(chan struct{})
	client := serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/api/show" {
			shows.Add(1)
			entered <- struct{}{}
			<-release
			return serviceResponse(http.StatusOK, smallModel), nil
		}
		return serviceResponse(http.StatusOK, ollamaAnswer), nil
	}))
	type result struct {
		reply aiservices.Reply
		err   error
	}
	results := make(chan result, callers)
	ready := make(chan struct{})
	ctx := t.Context()
	classify := func() {
		prompt := ollamaPrompt()
		ready <- struct{}{}

		reply, err := client.Classify(ctx, prompt)

		results <- result{reply, err}
	}

	go classify()
	<-ready
	select {
	case <-entered:
	case got := <-results:
		t.Fatalf("first call skipped show: %+v", got)
	}
	go classify()
	<-ready
	close(release)

	for range callers {
		got := <-results
		if got.err != nil || got.reply != (aiservices.Reply{Text: "A", Stop: aiservices.Done}) {
			t.Errorf("chat = %+v, %v", got.reply, got.err)
		}
	}
	if got := shows.Load(); got != 1 {
		t.Errorf("show calls = %d, want one", got)
	}
}

func TestShouldHonorDeadlineWhileWaitingForOllamaLimit(t *testing.T) {
	t.Parallel()
	const waiterTimeout = 100 * time.Millisecond
	const lookupTimeout = 2 * time.Second
	entered := make(chan struct{})
	release := make(chan struct{})
	client := serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/api/show" {
			close(entered)
			select {
			case <-release:
				return serviceResponse(http.StatusOK, smallModel), nil
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		}
		return serviceResponse(http.StatusOK, ollamaAnswer), nil
	}))
	lookup, stop := context.WithTimeout(t.Context(), lookupTimeout)
	defer stop()
	first := make(chan error, 1)
	go func() {
		_, err := client.Classify(lookup, ollamaPrompt())
		first <- err
	}()
	select {
	case <-entered:
	case err := <-first:
		t.Fatalf("first call skipped show: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), waiterTimeout)
	defer cancel()

	_, err := client.Classify(ctx, ollamaPrompt())

	close(release)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("waiting call returned %v, want deadline exceeded", err)
	}
	if err := <-first; err != nil {
		t.Errorf("first lookup ended before the waiter released it: %v", err)
	}
}

func TestShouldSendNativeOllamaChat(t *testing.T) {
	t.Parallel()
	var golden struct {
		Model    string
		Messages []struct{ Content string }
		Format   struct {
			Schema struct {
				Value json.RawMessage `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	decodeFixture(t, providerFixtures+"Golden/Requests/ollama.json", &golden)
	prompt := aiservices.Prompt{System: golden.Messages[0].Content, User: golden.Messages[1].Content, Schema: golden.Format.Schema.Value}
	var urls, bodies []string
	client := serviceClient(t, serviceSetup(aiservices.Ollama, golden.Model, func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodPost || request.Header.Get("Accept") != "application/json" || request.Header.Get("Content-Type") != "application/json" || request.Header.Values("Authorization") != nil {
			t.Errorf("unexpected POST %s %v", request.Method, request.Header)
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		urls = append(urls, request.URL.String())
		bodies = append(bodies, string(body))
		if request.URL.Path == "/api/show" {
			return serviceResponse(200, smallModel), nil
		}
		return serviceResponse(200, ollamaAnswer), nil
	}))

	for range 2 {
		checkOllamaAnswer(t, client, prompt, aiservices.Reply{Text: "A", Stop: aiservices.Done})
	}

	if !slices.Equal(urls, []string{localOrigin + "/api/show", localOrigin + "/api/chat", localOrigin + "/api/chat"}) {
		t.Fatalf("requests = %v", urls)
	}
	if bodies[0] != `{"model":"llama3.2"}` || bodies[1] != bodies[2] {
		t.Error("wrong model lookup or inconsistent chat bytes")
	}
	messages := ollamaMessages(t, prompt)
	want := fmt.Sprintf(`{"model":"llama3.2","messages":%s,"stream":false,"format":%s,"truncate":false,"shift":false,"options":{"temperature":0,"num_ctx":1024,"num_predict":4096}}`, messages, prompt.Schema)
	if strings.TrimSpace(bodies[1]) != want {
		t.Errorf("unexpected native chat: %.160s", bodies[1])
	}
}

func ollamaMessages(t *testing.T, prompt aiservices.Prompt) string {
	t.Helper()
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	const escapeHTML = false
	encoder.SetEscapeHTML(escapeHTML)
	if err := encoder.Encode([]struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{{"system", prompt.System}, {"user", prompt.User}}); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(output.String())
}

func ollamaSizeClient(t *testing.T, status int, body string, record func(int)) aiservices.Client {
	t.Helper()
	var shows int
	return serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/api/show" {
			shows++
			if shows > 1 {
				return serviceResponse(200, smallModel), nil
			}
			if status == 0 {
				return nil, io.EOF
			}
			return serviceResponse(status, body), nil
		}
		var chat struct {
			Options struct {
				Size int `json:"num_ctx"`
			}
		}
		if err := json.NewDecoder(request.Body).Decode(&chat); err != nil {
			return nil, err
		}
		record(chat.Options.Size)
		return serviceResponse(200, ollamaAnswer), nil
	}))
}

func TestShouldSizeOllamaContext(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, suffix string
		limit, want  int
	}{
		{"count UTF-16 units", "", 16384, 9096}, {"round down", "x", 16384, 9096}, {"cap at model limit", "", 8192, 8192},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()
			prompt := ollamaPrompt()
			prompt.System = strings.Repeat("s", 4999)
			prompt.User = strings.Repeat("u", 4999) + "\U00010000" + tc.suffix
			var sizes []int
			client := ollamaSizeClient(t, http.StatusOK, fmt.Sprintf(`{"model_info":{"general.architecture":"x","x.context_length":%d,"y.context_length":10},"serving_context_length":12}`, tc.limit), func(size int) { sizes = append(sizes, size) })

			_, err := client.Classify(t.Context(), prompt)

			if err != nil || !slices.Equal(sizes, []int{tc.want}) {
				t.Errorf("context sizes = %v, %v, want [%d]", sizes, err, tc.want)
			}
		})
	}
}

func TestShouldContinueAfterOllamaShowFailure(t *testing.T) {
	t.Parallel()
	cases := map[string]string{"EOF": "", "404": smallModel, "broken": "{", "null": `{"model_info":null}`, "empty": `{"model_info":{"general.architecture":"",".context_length":1}}`, "missing": `{"model_info":{"general.architecture":"x"}}`}
	for _, limit := range []string{"0", "-1", `"8"`, "1.5", "9223372036854775808"} {
		cases[limit] = strings.Replace(smallModel, "1024", limit, 1)
	}
	for name, body := range cases {
		t.Run("should retry after "+name, func(t *testing.T) {
			t.Parallel()
			status := 200
			switch name {
			case "EOF":
				status = 0
			case "404":
				status = 404
			}
			var sizes []int
			client := ollamaSizeClient(t, status, body, func(size int) { sizes = append(sizes, size) })
			prompt := ollamaPrompt()
			const estimatedSize, modelLimit = 4097, 1024
			want := []int{estimatedSize, modelLimit}

			for range want {
				_, err := client.Classify(t.Context(), prompt)
				if err != nil {
					t.Fatal(err)
				}
			}

			if !slices.Equal(sizes, want) {
				t.Errorf("context sizes = %v, want %v", sizes, want)
			}
		})
	}
}

func TestShouldStopOllamaOnCancellation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path  string
		cause error
	}{
		{"show", context.Canceled}, {"tags", context.Canceled}, {"show", context.DeadlineExceeded}, {"tags", context.DeadlineExceeded},
	} {
		t.Run("should stop "+tc.path+" on "+tc.cause.Error(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				var calls int
				client := serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
					calls++
					if request.URL.Path != "/api/"+tc.path {
						t.Errorf("unexpected path %s", request.URL.Path)
					}
					if errors.Is(tc.cause, context.Canceled) {
						cancel()
					}
					<-ctx.Done()
					return nil, ctx.Err()
				}))
				var err error
				var reply aiservices.Reply
				var key aiservices.KeyResult
				if tc.path == "show" {
					reply, err = client.Classify(ctx, ollamaPrompt())
				} else {
					key, err = client.TestKey(ctx)
				}
				if !errors.Is(err, tc.cause) || calls != 1 || reply != (aiservices.Reply{}) || key != (aiservices.KeyResult{}) {
					t.Errorf("calls %d reply %+v key %+v error %v", calls, reply, key, err)
				}
			})
		})
	}
}

func TestShouldRejectInvalidOllamaSchema(t *testing.T) {
	t.Parallel()
	client := serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(*http.Request) (*http.Response, error) { t.Error("sent invalid schema"); return nil, io.EOF }))
	prompt := ollamaPrompt()
	prompt.Schema = []byte("[]")

	checkOllamaError(t, client, prompt, airequests.Error{Kind: airequests.BadRequest, Message: "invalid schema"})
}

func TestShouldReadOllamaContent(t *testing.T) {
	t.Parallel()
	var saved struct {
		Choices []struct {
			Message struct{ Content string }
			Finish  string `json:"finish_reason"`
		}
		Usage struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		}
	}
	decodeFixture(t, "messages/fixtures/cli/providers/ollama_completion.json", &saved)
	choice := saved.Choices[0]
	body := fmt.Sprintf(`{"message":{"content":%q},"done_reason":%q,"prompt_eval_count":%d,"eval_count":%d}`, choice.Message.Content, choice.Finish, saved.Usage.Input, saved.Usage.Output)
	client := ollamaChat(t, 200, body)
	prompt := ollamaPrompt()

	checkOllamaAnswer(t, client, prompt, aiservices.Reply{Stop: aiservices.Done, Usage: &aiservices.Usage{Input: 3000, Output: 400}})
	for _, reason := range []string{`"stop"`, `"length"`, `"load"`, `"unknown"`, "null", "7", ""} {
		t.Run("should read reason "+reason, func(t *testing.T) {
			t.Parallel()
			stop := aiservices.Done
			if reason == `"length"` {
				stop = aiservices.Truncated
			}
			field := ""
			if reason != "" {
				field = `,"done_reason":` + reason
			}
			answer := `{"message":{"content":"A","thinking":"B"},"prompt_eval_count":500,"prompt_eval_cached_count":50,"eval_count":400` + field + "}"
			client := ollamaChat(t, 200, answer)
			prompt := ollamaPrompt()

			checkOllamaAnswer(t, client, prompt, aiservices.Reply{Text: "A", Stop: stop, Usage: &aiservices.Usage{Input: 500, Output: 400}})
		})
	}
}

func TestShouldRequireBothOllamaCounts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		fields string
		usage  *aiservices.Usage
	}{
		{fmt.Sprintf(`"prompt_eval_count":%d,"eval_count":1`, maxTokenCount), &aiservices.Usage{Input: maxTokenCount, Output: 1}},
		{`"prompt_eval_count":1`, nil},
		{`"eval_count":1`, nil},
		{`"prompt_eval_count":1,"eval_count":null`, nil},
		{`"eval_count":1,"prompt_eval_count":null`, nil},
		{`"prompt_eval_count":0,"eval_count":0`, &aiservices.Usage{}},
	} {
		outcome := "should omit usage for "
		if tc.usage != nil {
			outcome = "should report usage for "
		}
		t.Run(outcome+tc.fields, func(t *testing.T) {
			t.Parallel()
			client := ollamaChat(t, 200, `{"message":{"content":"A"},`+tc.fields+"}")
			prompt := ollamaPrompt()

			checkOllamaAnswer(t, client, prompt, aiservices.Reply{Text: "A", Stop: aiservices.Done, Usage: tc.usage})
		})
	}
}

func TestShouldRejectUnreadableOllamaChat(t *testing.T) {
	t.Parallel()
	cases := []string{fmt.Sprintf(`{"message":{"content":"A"},"prompt_eval_count":%d,"eval_count":1}`, maxTokenCount+1), "", ollamaAnswer + "{}", "{}", `{"Message":{"content":"A"}}`, `{"message":{}}`, `{"message":{"content":null}}`, `{"message":{"content":1}}`}
	for _, field := range []string{"prompt_eval_count", "eval_count"} {
		for _, value := range []string{"-1", "1.5", `"2"`, "9223372036854775808"} {
			cases = append(cases, fmt.Sprintf(`{"message":{"content":"A"},"%s":%s}`, field, value))
		}
	}
	for _, body := range cases {
		t.Run("should reject "+body, func(t *testing.T) {
			t.Parallel()
			client := ollamaChat(t, 200, body)
			prompt := ollamaPrompt()

			checkOllamaError(t, client, prompt, airequests.Error{Kind: airequests.Server, Message: "Ollama sent a reply jobranger could not read"})
		})
	}
}

func TestShouldHideOllamaFailureDetail(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		want       airequests.Error
	}{
		{"prompt", `{"error":"the prompt is longer than the context length currently available to the model..."}`, airequests.Error{Kind: airequests.BadRequest, Status: 400, Message: "HTTP 400"}},
		{"object", `{"error":{"message":"private"}}`, airequests.Error{Kind: airequests.BadRequest, Status: 400, Message: "HTTP 400"}},
		{"rate", `{"error":{"message":"private"}}`, airequests.Error{Kind: airequests.RateLimit, Status: 429, Message: "HTTP 429", RetryAfter: 3 * time.Second}},
		{"EOF", "", airequests.Error{Kind: airequests.Connection, Message: "Connection error."}},
	} {
		t.Run("should hide "+tc.name, func(t *testing.T) {
			t.Parallel()
			client := ollamaChat(t, tc.want.Status, tc.body)
			prompt := ollamaPrompt()

			checkOllamaError(t, client, prompt, tc.want)
		})
	}
}

func ollamaTags(t *testing.T, id string, status int, body string) aiservices.Client {
	t.Helper()
	return serviceClient(t, serviceSetup(aiservices.Ollama, id, func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodGet || request.URL.String() != localOrigin+"/api/tags" {
			t.Errorf("tags = %s %s", request.Method, request.URL)
		}
		if status == 0 {
			return nil, io.EOF
		}
		return serviceResponse(status, body), nil
	}))
}

func checkOllamaKey(t *testing.T, got aiservices.KeyResult, err error, want aiservices.KeyResult) {
	t.Helper()
	if err != nil || got != want {
		t.Errorf("key = %+v, %v, want %+v", got, err, want)
	}
}

func TestShouldFindOllamaTag(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id, models string
		found      bool
	}{
		{"a", `[{"name":"a"}]`, true}, {"a", `[{"name":"b"},{"name":"a:latest"}]`, true}, {"a", "[]", false}, {"a", `[{"name":"A"},{"name":"a:other"}]`, false}, {"llama3.2:8b", `[{"name":"llama3.2:8b"}]`, true}, {"llama3.2:8b", `[{"name":"llama3.2:8b:latest"}]`, false}, {"box:80/a", `[{"name":"box:80/a:latest"}]`, true},
	} {
		t.Run("should check "+tc.models, func(t *testing.T) {
			t.Parallel()
			message := "Ollama has no model named " + tc.id + ". Pull it with: ollama pull " + tc.id
			if tc.found {
				message = "Ollama has " + tc.id
			}
			client := ollamaTags(t, tc.id, 200, `{"models":`+tc.models+"}")

			got, err := client.TestKey(t.Context())

			want := aiservices.KeyResult{OK: tc.found, Message: message}
			checkOllamaKey(t, got, err, want)
		})
	}
}

func TestShouldReportUnavailableOllama(t *testing.T) {
	t.Parallel()
	cases := []string{"", "{}", `{"models":null}`}
	for _, tail := range []string{"null", "{}", `{"name":null}`, `{"name":1}`} {
		cases = append(cases, `{"models":[{"name":"a"},`+tail+"]}")
	}
	for _, body := range cases {
		t.Run("should refuse "+body, func(t *testing.T) {
			t.Parallel()
			status := 200
			if body == "" {
				status = 0
			}
			client := ollamaTags(t, "a", status, body)

			got, err := client.TestKey(t.Context())

			want := aiservices.KeyResult{Message: "No Ollama answered at " + localOrigin + ". Start it with: ollama serve"}
			checkOllamaKey(t, got, err, want)
		})
	}
}

func TestShouldExplainOllamaStatus(t *testing.T) {
	t.Parallel()
	for status, message := range map[int]string{
		401: "refused the request (HTTP 401). Check its access settings", 403: "refused the request (HTTP 403). Check its access settings", 429: "is limiting requests (HTTP 429). Try again later", 503: "failed (HTTP 503). Check the Ollama logs", 529: "failed (HTTP 529). Check the Ollama logs", 500: "failed (HTTP 500). Check the Ollama logs", 302: "failed (HTTP 302). Check the Ollama logs", 400: "answered HTTP 400. Check ollama_url", 404: "answered HTTP 404. Check ollama_url",
	} {
		t.Run(fmt.Sprintf("should explain %d", status), func(t *testing.T) {
			t.Parallel()
			client := ollamaTags(t, "a", status, `{"error":{"message":"private"}}`)

			got, err := client.TestKey(t.Context())

			want := aiservices.KeyResult{Message: "Ollama at " + localOrigin + " " + message}
			checkOllamaKey(t, got, err, want)
		})
	}
}

func TestShouldKeepOllamaSchemaBytes(t *testing.T) {
	t.Parallel()
	prompt := ollamaPrompt()
	prompt.Schema = []byte(` { "format": true, "truncate": false } `)
	var chat []byte
	client := serviceClient(t, serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/api/show" {
			return serviceResponse(200, smallModel), nil
		}
		body, err := io.ReadAll(request.Body)
		chat = body
		return serviceResponse(200, ollamaAnswer), err
	}))

	checkOllamaAnswer(t, client, prompt, aiservices.Reply{Text: "A", Stop: aiservices.Done})
	if !bytes.Contains(chat, prompt.Schema) {
		t.Errorf("schema changed in %s", chat)
	}
}
