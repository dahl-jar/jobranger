package aiservicestests

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
)

const (
	anthropicModel = "claude-sonnet-5-5"
	counts         = `"input_tokens":1,"output_tokens":2`
	emptyMessage   = `{"content":[],"usage":{` + counts + `}}`
)

func anthropicPrompt() aiservices.Prompt {
	return aiservices.Prompt{System: "S", User: "U", Schema: []byte("{}")}
}

func anthropicResponse(t *testing.T, status int, body string) aiservices.Client {
	t.Helper()
	setup := serviceSetup(aiservices.Anthropic, anthropicModel, func(*http.Request) (*http.Response, error) { return serviceResponse(status, body), nil })
	setup.SupportsEffort = true
	return serviceClient(t, setup)
}

func checkAnthropicRequest(t *testing.T, req *http.Request, method, address string) {
	t.Helper()
	if req == nil {
		t.Fatal("no request")
	}
	if req.Method != method || req.URL.String() != address {
		t.Errorf("got %s %s, want %s %s", req.Method, req.URL, method, address)
	}
	want := http.Header{"Authorization": {"Bearer abcdefghijkl"}, "Anthropic-Version": {"2026-10-21"}, "Accept": {"application/json"}, "User-Agent": {""}}
	if method == http.MethodPost {
		want.Set("Content-Type", "application/json")
	}
	if len(req.Header) != len(want) {
		t.Errorf("unexpected headers: %v", req.Header)
	}
	for key, values := range want {
		if !slices.Equal(req.Header.Values(key), values) {
			t.Errorf("%s = %q, want %q", key, req.Header.Values(key), values)
		}
	}
}

func TestShouldSendAnthropicMessage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		effort bool
	}{{"with effort", true}, {"without effort", false}} {
		t.Run("should send "+tc.name, func(t *testing.T) {
			t.Parallel()
			prompt := fixturePrompt(t, providerFixtures+"Golden/Schemas/anthropic.json")
			var req *http.Request
			var bodies [][]byte
			setup := serviceSetup(aiservices.Anthropic, anthropicModel, func(r *http.Request) (*http.Response, error) {
				req = r
				body, err := io.ReadAll(r.Body)
				bodies = append(bodies, body)
				return serviceResponse(200, emptyMessage), err
			})
			setup.SupportsEffort = tc.effort
			client := serviceClient(t, setup)

			for range 2 {
				_, err := client.Classify(t.Context(), prompt)
				if err != nil {
					t.Fatal(err)
				}
			}

			checkAnthropicRequest(t, req, http.MethodPost, "https://api.anthropic.com/v1/messages")
			if len(bodies) != 2 || !bytes.Equal(bodies[0], bodies[1]) {
				t.Fatal("expected two identical messages")
			}
			golden := fixtureFile(t, providerFixtures+"Golden/Requests/anthropic.json")
			if !tc.effort {
				golden = bytes.Replace(golden, []byte(`,"effort":"low"`), nil, 1)
			}
			checkAnthropicBody(t, bodies[0], golden, prompt.Schema)
		})
	}
}

func checkAnthropicBody(t *testing.T, body, golden, schema []byte) {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, schema); err != nil {
		t.Fatal(err)
	}
	want := bytes.Replace(golden, compact.Bytes(), schema, 1)
	if !bytes.Equal(body, want) || !bytes.Contains(body, []byte("<html> &")) || !bytes.Contains(body, schema) || bytes.HasSuffix(body, []byte("\n")) {
		t.Error("request differs from golden bytes with original schema")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	if _, err := decoder.Token(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"max_tokens", "messages", "model", "output_config", "system"} {
		key, err := decoder.Token()
		if err != nil || key != name {
			t.Fatalf("key = %v (%v), want %s", key, err, name)
		}
		if err := decoder.Decode(new(json.RawMessage)); err != nil {
			t.Fatal(err)
		}
	}
	gotJSON, wantJSON := jsontext.Value(body), jsontext.Value(golden)
	if err := gotJSON.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	if err := wantJSON.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Error("parsed message differs from golden request")
	}
}

func checkUnreadableAnthropic(t *testing.T, err error) {
	t.Helper()
	checkServiceError(t, err, airequests.Error{Kind: airequests.Server, Message: "Anthropic sent a reply jobranger could not read"})
}

func TestShouldRejectInvalidAnthropicSchemas(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "null", "{", "{}{}", "[]", `"x"`, "1"} {
		t.Run("should reject schema "+raw, func(t *testing.T) {
			t.Parallel()
			calls := 0
			client := serviceClient(t, serviceSetup(aiservices.Anthropic, anthropicModel, func(*http.Request) (*http.Response, error) { calls++; return serviceResponse(200, emptyMessage), nil }))
			prompt := aiservices.Prompt{Schema: []byte(raw)}

			reply, err := client.Classify(t.Context(), prompt)

			if calls != 0 || reply != (aiservices.Reply{}) {
				t.Errorf("calls = %d, reply = %+v, want no sends or reply", calls, reply)
			}
			checkServiceError(t, err, airequests.Error{Kind: airequests.BadRequest, Message: "invalid schema"})
		})
	}
}

func checkAnthropicReply(t *testing.T, body, text string, stop aiservices.Stop, usage aiservices.Usage) {
	t.Helper()
	client := anthropicResponse(t, http.StatusOK, body)
	prompt := anthropicPrompt()

	got, err := client.Classify(t.Context(), prompt)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != text || got.Stop != stop || got.ReportedCostUSD != nil || got.Usage == nil || *got.Usage != usage {
		t.Errorf("reply = %+v, usage = %+v, want %q %v %+v without cost", got, got.Usage, text, stop, usage)
	}
}

func TestShouldReadAnthropicUsage(t *testing.T) {
	t.Parallel()
	t.Run("should read maximum input", func(t *testing.T) {
		t.Parallel()
		body := fmt.Sprintf(`{"content":[],"usage":{"input_tokens":%d,"output_tokens":2}}`, maxTokenCount)

		checkAnthropicReply(t, body, "", aiservices.Done, aiservices.Usage{Input: maxTokenCount, Output: 2})
	})
	const split = `,"cache_creation":{"ephemeral_5m_input_tokens":3,"ephemeral_1h_input_tokens":4}`
	const flat = `,"cache_creation_input_tokens":9`
	for _, tc := range []struct {
		name, extra string
		short, long int64
	}{
		{"split", flat + split, 3, 4}, {"bad flat", `,"cache_creation_input_tokens":-1` + split, 3, 4}, {"null split", flat + `,"cache_creation":null`, 9, 0}, {"flat", flat, 9, 0}, {"null counts", `,"cache_creation_input_tokens":null,"cache_read_input_tokens":null`, 0, 0},
	} {
		t.Run("should read "+tc.name, func(t *testing.T) {
			t.Parallel()

			checkAnthropicReply(t, strings.Replace(emptyMessage, counts, counts+tc.extra, 1), "", aiservices.Done, aiservices.Usage{Input: 1, Output: 2, CacheWrite5m: tc.short, CacheWrite1h: tc.long})
		})
	}
	t.Run("should read anthropic_message", func(t *testing.T) {
		t.Parallel()
		body := fixtureFile(t, "messages/fixtures/cli/providers/anthropic_message.json")

		checkAnthropicReply(t, string(body), "", aiservices.Done, aiservices.Usage{Input: 500, CacheRead: 2500, Output: 400})
	})
}

func TestShouldJoinAnthropicText(t *testing.T) {
	t.Parallel()
	body := `{"content":null,"content":[{"type":"text","text":"A"},{"type":"thinking","text":"X"},{"type":"thinking","text":1},{"type":"tool_use","text":5},{"type":"text"},{"type":"text","text":null},{"type":1,"type":"text","text":"C","text":"B"}],"usage":{"input_tokens":-1,` + counts + `}}`

	checkAnthropicReply(t, body, "AB", aiservices.Done, aiservices.Usage{Input: 1, Output: 2})
}

func rejectAnthropicMessage(t *testing.T, body string) {
	t.Helper()
	client := anthropicResponse(t, http.StatusOK, body)
	prompt := anthropicPrompt()

	reply, err := client.Classify(t.Context(), prompt)

	if reply != (aiservices.Reply{}) {
		t.Errorf("unexpected reply: %+v", reply)
	}
	checkUnreadableAnthropic(t, err)
}

func TestShouldReportAnthropicStops(t *testing.T) {
	t.Parallel()
	for raw, stop := range map[string]aiservices.Stop{`"refusal"`: aiservices.Refusal, `"max_tokens"`: aiservices.Truncated, `"model_context_window_exceeded"`: aiservices.Truncated, `"REFUSAL"`: aiservices.Done, "null": aiservices.Done} {
		t.Run("should map stop reason "+raw, func(t *testing.T) {
			t.Parallel()
			body := `{"stop_reason":` + raw + "," + emptyMessage[1:]

			checkAnthropicReply(t, body, "", stop, aiservices.Usage{Input: 1, Output: 2})
		})
	}
}

func TestShouldRejectBrokenAnthropicMessages(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{"schema_enforcement_failed": `{"stop_reason":"schema_enforcement_failed",` + emptyMessage[1:], "unfinished": "{", "array": "[]", "trailing": emptyMessage + "{}", "missing content": `{"usage":{` + counts + "}}", "numeric stop": `{"stop_reason":1,` + emptyMessage[1:]} {
		t.Run("should reject "+name, func(t *testing.T) {
			t.Parallel()

			rejectAnthropicMessage(t, body)
		})
	}
	for _, raw := range []string{"null", "{}", "[1]", "[{}]", `[{"type":null}]`, `[{"type":1}]`, `[{"type":"text","text":1}]`} {
		t.Run("should reject content "+raw, func(t *testing.T) {
			t.Parallel()

			rejectAnthropicMessage(t, strings.Replace(emptyMessage, "[]", raw, 1))
		})
	}
}

func TestShouldRejectInvalidAnthropicCounts(t *testing.T) {
	t.Parallel()
	const split = `,"cache_creation":`
	const short = `"ephemeral_5m_input_tokens":3`
	const long = `"ephemeral_1h_input_tokens":4`
	for name, raw := range map[string]string{
		"missing usage": `{"content":[]}`, "usage array": `{"content":[],"usage":[]}`,
		"excess input":    fmt.Sprintf(`{"content":[],"usage":{"input_tokens":%d,"output_tokens":2}}`, maxTokenCount+1),
		"missing input":   strings.Replace(emptyMessage, `"input_tokens":1,`, "", 1),
		"wrong case":      strings.Replace(emptyMessage, "output_tokens", "Output_tokens", 1),
		"negative output": strings.Replace(emptyMessage, ":2", ":-1", 1),
	} {
		t.Run("should reject "+name, func(t *testing.T) {
			t.Parallel()

			rejectAnthropicMessage(t, raw)
		})
	}
	for _, input := range []string{"null", `"1"`, "1.5", "1e2", "9223372036854775808", "-1"} {
		t.Run("should reject input "+input, func(t *testing.T) {
			t.Parallel()

			rejectAnthropicMessage(t, strings.Replace(emptyMessage, ":1", ":"+input, 1))
		})
	}
	for name, extra := range map[string]string{"read": `,"cache_read_input_tokens":-1`, "flat": `,"cache_creation_input_tokens":-1`, "number": split + "1", "no hour": split + "{" + short + "}", "no minutes": split + "{" + long + "}", "negative minutes": split + `{"ephemeral_5m_input_tokens":-1,` + long + "}", "negative hour": split + "{" + short + `,"ephemeral_1h_input_tokens":-1}`} {
		t.Run("should reject cache "+name, func(t *testing.T) {
			t.Parallel()

			rejectAnthropicMessage(t, strings.Replace(emptyMessage, counts, counts+extra, 1))
		})
	}
}

func anthropicFailure(message string) string {
	return `{"type":"error","error":{"type":"overloaded_error","message":"` + message + `"}}`
}

func TestShouldReportAnthropicErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		method, detail string
		want           airequests.Error
	}{
		{"POST", "abcdefghijkl", airequests.Error{Kind: airequests.BadRequest, Status: 400, Message: "HTTP 400"}},
		{"POST", "busy", airequests.Error{Kind: airequests.Overloaded, Status: 529, Message: "HTTP 529: busy"}},
		{"GET", "busy", airequests.Error{Kind: airequests.Overloaded, Status: 529, Message: "HTTP 529: busy"}},
	} {
		t.Run("should report "+tc.method+" "+tc.want.Kind.String(), func(t *testing.T) {
			t.Parallel()
			client := anthropicResponse(t, tc.want.Status, anthropicFailure(tc.detail))
			var err error

			if tc.method == "GET" {
				_, err = client.TestKey(t.Context())
			} else {
				_, err = client.Classify(t.Context(), anthropicPrompt())
			}

			checkServiceError(t, err, tc.want)
		})
	}
}

func TestShouldTestAnthropicKey(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		status int
		body   string
		valid  bool
	}{
		{200, `{"id":"other"}`, true}, {299, `{"id":""}`, true}, {200, "{}", false}, {200, `{"ID":"a"}`, false}, {200, `{"id":null}`, false}, {200, `{"id":1}`, false}, {204, "", false}, {200, `{"id":"a"}{}`, false},
	} {
		t.Run("should check id in "+tc.body, func(t *testing.T) {
			t.Parallel()
			var req *http.Request
			client := serviceClient(t, serviceSetup(aiservices.Anthropic, "a/b +?", func(r *http.Request) (*http.Response, error) {
				req = r
				return serviceResponse(tc.status, tc.body), nil
			}))

			got, err := client.TestKey(t.Context())

			checkAnthropicRequest(t, req, http.MethodGet, "https://api.anthropic.com/v1/models/a%2Fb%20%2B%3F")
			if req.Body != nil {
				t.Error("GET has a body")
			}
			if !tc.valid {
				checkUnreadableAnthropic(t, err)
				if got != (aiservices.KeyResult{}) {
					t.Errorf("unexpected result: %+v", got)
				}
				return
			}
			if err != nil || got != (aiservices.KeyResult{OK: true, Message: "Key works"}) {
				t.Errorf("key = %+v, %v, want Key works", got, err)
			}
		})
	}
}

func TestShouldExplainRejectedAnthropicKeys(t *testing.T) {
	t.Parallel()
	client := anthropicResponse(t, http.StatusBadRequest, anthropicFailure("bad  field"))

	got, err := client.TestKey(t.Context())

	const message = "Anthropic refused the key check. Check the key and its workspace or project settings. Anthropic said: bad field"
	if err != nil || got != (aiservices.KeyResult{Message: message}) {
		t.Errorf("key = %+v, %v, want %q", got, err, message)
	}
}

func TestShouldStopAnthropicCallsWhenCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := 0
	client := serviceClient(t, serviceSetup(aiservices.Anthropic, anthropicModel, func(*http.Request) (*http.Response, error) { calls++; return serviceResponse(200, emptyMessage), nil }))
	prompt := anthropicPrompt()

	_, err := client.Classify(ctx, prompt)

	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Errorf("POST error = %v, calls = %d, want canceled without sending", err, calls)
	}

	_, err = client.TestKey(ctx)

	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Errorf("GET error = %v, calls = %d, want canceled without sending", err, calls)
	}
}
