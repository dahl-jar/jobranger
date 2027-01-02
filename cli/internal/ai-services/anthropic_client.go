package aiservices

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"strconv"
	"strings"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const (
	anthropicURL     = "https://api.anthropic.com/v1"
	anthropicVersion = "2026-10-21"

	anthropicStatus = true
)

type anthropicClient struct {
	sender         *airequests.Client
	key, id        string
	supportsEffort bool
}

var _ Client = (*anthropicClient)(nil)

func (client *anthropicClient) headers() http.Header {
	headers := anthropicHeaders(client.key)
	headers.Set("Accept", jsonMediaType)
	return headers
}

func anthropicHeaders(key string) http.Header {
	return http.Header{
		"Authorization":     {bearerPrefix + key},
		"Anthropic-Version": {anthropicVersion},
	}
}

func newAnthropic(id, key string, effort bool, requests *airequests.Client) Client {
	return &anthropicClient{sender: requests, key: key, id: id, supportsEffort: effort}
}

func (client *anthropicClient) Classify(ctx context.Context, prompt Prompt) (Reply, error) {
	if err := schemaObject(prompt.Schema); err != nil {
		return Reply{}, err
	}
	headers := client.headers()
	headers.Set("Content-Type", jsonMediaType)
	response, err := client.sender.Send(ctx, airequests.Request{
		Method: http.MethodPost, URL: anthropicURL + "/messages", Header: headers, Body: client.messageBody(prompt),
	})
	if err != nil {
		return Reply{}, err
	}
	if !successful(response) {
		return Reply{}, airequests.StatusError(response, anthropicStatus, client.key)
	}
	reply, ok := anthropicReply(response.Body)
	if !ok {
		label, _ := serviceLabel(Anthropic)
		return Reply{}, airequests.UnreadableError(label)
	}
	return reply, nil
}

func (client *anthropicClient) messageBody(prompt Prompt) []byte {
	body := strconv.AppendInt([]byte(`{"max_tokens":`), maxOutputTokens, 10)
	body = append(body, `,"messages":[{"role":"user","content":`...)
	body = jsonvalues.AppendString(body, prompt.User)
	body = append(body, `}],"model":`...)
	body = jsonvalues.AppendString(body, client.id)
	body = append(body, `,"output_config":{"format":{"type":"json_schema","schema":`...)
	body = append(body, prompt.Schema...)
	body = append(body, '}')
	if client.supportsEffort {
		body = append(body, `,"effort":`...)
		body = jsonvalues.AppendString(body, lowEffort)
	}
	body = append(body, `},"system":[{"type":"text","text":`...)
	body = jsonvalues.AppendString(body, prompt.System)
	return append(body, `,"cache_control":{"type":"ephemeral"}}]}`...)
}

func anthropicReply(body []byte) (Reply, bool) {
	fields, ok := responseFields(body)
	if !ok {
		return Reply{}, false
	}
	text, ok := anthropicText(fields["content"])
	if !ok {
		return Reply{}, false
	}
	counts, ok := fields.Fields("usage")
	if !ok {
		return Reply{}, false
	}
	usage, ok := anthropicUsage(counts)
	if !ok {
		return Reply{}, false
	}
	stop, ok := anthropicStop(fields["stop_reason"])
	if !ok {
		return Reply{}, false
	}
	return Reply{Text: text, Stop: stop, Usage: usage}, true
}

func anthropicText(raw jsontext.Value) (string, bool) {
	items, ok := jsonvalues.ReadItems(raw)
	if !ok {
		return "", false
	}
	var text strings.Builder
	for _, item := range items {
		block, ok := jsonvalues.ReadFields(item)
		if !ok {
			return "", false
		}
		kind, ok := block.Text("type")
		if !ok {
			return "", false
		}
		if kind != "text" || absent(block["text"]) {
			continue
		}
		value, ok := block.Text("text")
		if !ok {
			return "", false
		}
		text.WriteString(value)
	}
	return text.String(), true
}

func anthropicOptionalCount(raw jsontext.Value) (int64, bool) {
	if absent(raw) {
		return 0, true
	}
	return tokenCount(raw)
}

func anthropicUsage(fields jsonvalues.Fields) (*Usage, bool) {
	input, ok := tokenCount(fields["input_tokens"])
	if !ok {
		return nil, false
	}
	output, ok := tokenCount(fields["output_tokens"])
	if !ok {
		return nil, false
	}
	read, ok := anthropicOptionalCount(fields["cache_read_input_tokens"])
	if !ok {
		return nil, false
	}
	usage := &Usage{Input: input, Output: output, CacheRead: read}
	if absent(fields["cache_creation"]) {
		usage.CacheWrite5m, ok = anthropicOptionalCount(fields["cache_creation_input_tokens"])
		return usage, ok
	}
	split, ok := fields.Fields("cache_creation")
	if !ok {
		return nil, false
	}
	usage.CacheWrite5m, ok = tokenCount(split["ephemeral_5m_input_tokens"])
	if !ok {
		return nil, false
	}
	usage.CacheWrite1h, ok = tokenCount(split["ephemeral_1h_input_tokens"])
	return usage, ok
}

func anthropicStop(raw jsontext.Value) (Stop, bool) {
	if absent(raw) {
		return Done, true
	}
	reason, ok := jsonvalues.ReadString(raw)
	if !ok {
		return 0, false
	}
	switch reason {
	case "refusal":
		return Refusal, true
	case "max_tokens", "model_context_window_exceeded":
		return Truncated, true
	case "schema_enforcement_failed":
		return 0, false
	default:
		return Done, true
	}
}

func (client *anthropicClient) TestKey(ctx context.Context) (KeyResult, error) {
	response, err := client.sender.Send(ctx, airequests.Request{
		Method: http.MethodGet, URL: anthropicURL + modelsPath + "/" + pathSegment(client.id), Header: client.headers(),
	})
	if err != nil {
		return KeyResult{}, err
	}
	label, _ := serviceLabel(Anthropic)
	if !successful(response) {
		return rejectedKey(response, anthropicStatus, label, client.id, client.key)
	}
	fields, ok := responseFields(response.Body)
	if !ok {
		return KeyResult{}, airequests.UnreadableError(label)
	}
	if _, ok := fields.Text("id"); !ok {
		return KeyResult{}, airequests.UnreadableError(label)
	}
	return KeyResult{OK: true, Message: keySuccessMessage}, nil
}
