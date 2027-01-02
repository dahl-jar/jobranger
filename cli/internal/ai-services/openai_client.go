package aiservices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"math/big"
	"net/http"
	"strconv"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const (
	openAIURL      = "https://api.openai.com/v1"
	openRouterURL  = "https://openrouter.ai/api/v1"
	completionPath = "/chat/completions"

	cachePrefix    = "jobranger-"
	cacheHexLength = 16

	standardStatus = false
)

type openAIClient struct {
	sender                  *airequests.Client
	service, label, key, id string
	supportsEffort          bool
}

func newOpenAI(service, id, key string, effort bool, requests *airequests.Client) Client {
	label, _ := serviceLabel(service)
	return &openAIClient{sender: requests, service: service, label: label, key: key, id: id, supportsEffort: effort}
}

func (client *openAIClient) Classify(ctx context.Context, prompt Prompt) (Reply, error) {
	if err := schemaObject(prompt.Schema); err != nil {
		return Reply{}, err
	}
	body, err := client.completionBody(prompt)
	if err != nil {
		return Reply{}, err
	}
	reply, err := client.sender.Send(ctx, client.request(http.MethodPost, body))
	if err != nil {
		return Reply{}, err
	}
	if !successful(reply) {
		return Reply{}, airequests.StatusError(reply, standardStatus, client.key)
	}
	return client.completion(reply)
}

func (client *openAIClient) request(method string, body []byte) airequests.Request {
	root := openAIURL
	if client.service == OpenRouter {
		root = openRouterURL
	}
	header := make(http.Header)
	header.Set("Authorization", bearerPrefix+client.key)
	header.Set("Accept", jsonMediaType)
	path := completionPath
	switch {
	case method == http.MethodPost:
		header.Set("Content-Type", jsonMediaType)
	case client.service == OpenRouter:
		path = "/key"
	default:
		path = modelsPath + "/" + pathSegment(client.id)
	}
	return airequests.Request{Method: method, URL: root + path, Header: header, Body: body}
}

func (client *openAIClient) completionBody(prompt Prompt) ([]byte, error) {
	schema, valid := responseFields(prompt.Schema)
	title, ok := schema.Text("title")
	if !valid || !ok {
		return nil, &airequests.Error{Kind: airequests.BadRequest, Message: "schema has no title"}
	}
	body := jsonvalues.AppendString([]byte(`{"model":`), client.id)
	body = append(body, `,"messages":[{"role":"system","content":`...)
	body = jsonvalues.AppendString(body, prompt.System)
	body = append(body, `},{"role":"user","content":`...)
	body = jsonvalues.AppendString(body, prompt.User)
	body = append(body, `}],"max_completion_tokens":`...)
	body = append(body, strconv.Itoa(maxOutputTokens)...)
	if client.service == OpenAI {
		body = append(body, `,"prompt_cache_key":`...)
		body = jsonvalues.AppendString(body, chatCacheKey(prompt.System))
		if client.supportsEffort {
			body = append(body, `,"reasoning_effort":`...)
			body = jsonvalues.AppendString(body, lowEffort)
		}
	}
	body = append(body, `,"response_format":{"type":"json_schema","json_schema":{"schema":`...)
	body = append(body, prompt.Schema...)
	body = append(body, `,"name":`...)
	body = jsonvalues.AppendString(body, title)
	body = append(body, `,"strict":true}}`...)
	if client.service == OpenRouter {
		body = append(body, `,"provider":{"require_parameters":true,"data_collection":"deny"}`...)
	}
	return append(body, '}'), nil
}

func chatCacheKey(system string) string {
	digest := sha256.Sum256([]byte(system))
	return cachePrefix + hex.EncodeToString(digest[:])[:cacheHexLength]
}

func (client *openAIClient) completion(reply airequests.Reply) (Reply, error) {
	fields, ok := responseFields(reply.Body)
	if !ok {
		return Reply{}, airequests.UnreadableError(client.label)
	}
	if client.service == OpenRouter && routerError(reply.Status, fields) {
		return Reply{}, airequests.StatusError(reply, standardStatus, client.key)
	}
	text, stop, ok := firstAnswer(fields["choices"])
	if !ok {
		return Reply{}, airequests.UnreadableError(client.label)
	}
	answer := Reply{Text: text, Stop: stop}
	if absent(fields["usage"]) {
		return answer, nil
	}
	counts, ok := fields.Fields("usage")
	if !ok {
		return Reply{}, airequests.UnreadableError(client.label)
	}
	answer.Usage, ok = chatUsage(counts)
	if !ok {
		return Reply{}, airequests.UnreadableError(client.label)
	}
	if client.service == OpenRouter {
		answer.ReportedCostUSD, ok = routerCost(counts["cost"])
		if !ok {
			return Reply{}, airequests.UnreadableError(client.label)
		}
	}
	return answer, nil
}

func routerError(status int, fields jsonvalues.Fields) bool {
	return status == http.StatusOK && !absent(fields["error"]) && absent(fields["choices"])
}

func firstAnswer(raw jsontext.Value) (string, Stop, bool) {
	decoder := jsontext.NewDecoder(bytes.NewReader(raw), jsontext.AllowDuplicateNames(true))
	start, err := decoder.ReadToken()
	if err != nil || start.Kind() != '[' {
		return "", 0, false
	}
	first, err := decoder.ReadValue()
	if err != nil {
		return "", 0, false
	}
	choice, ok := jsonvalues.ReadFields(first)
	if !ok {
		return "", 0, false
	}
	return chatMessage(choice)
}

func chatMessage(choice jsonvalues.Fields) (string, Stop, bool) {
	reason, _, valid := chatText(choice["finish_reason"])
	if !valid || reason == "error" {
		return "", 0, false
	}
	message, ok := choice.Fields("message")
	if !ok {
		return "", 0, false
	}
	content, hasContent, valid := chatText(message["content"])
	if !valid {
		return "", 0, false
	}
	refusal, hasRefusal, valid := chatText(message["refusal"])
	if !valid {
		return "", 0, false
	}
	if !hasContent {
		content = refusal
	}
	switch {
	case hasRefusal || reason == "content_filter":
		return content, Refusal, true
	case reason == "length":
		return content, Truncated, true
	default:
		return content, Done, true
	}
}

func chatText(raw jsontext.Value) (text string, present, valid bool) {
	if absent(raw) {
		return "", false, true
	}
	text, valid = jsonvalues.ReadString(raw)
	return text, true, valid
}

func chatUsage(counts jsonvalues.Fields) (*Usage, bool) {
	prompt, ok := tokenCount(counts["prompt_tokens"])
	if !ok {
		return nil, false
	}
	output, ok := tokenCount(counts["completion_tokens"])
	if !ok {
		return nil, false
	}
	cached, ok := chatCachedTokens(counts)
	if !ok || cached > prompt {
		return nil, false
	}
	return &Usage{Input: prompt - cached, CacheRead: cached, Output: output}, true
}

func chatCachedTokens(counts jsonvalues.Fields) (int64, bool) {
	if absent(counts["prompt_tokens_details"]) {
		return 0, true
	}
	details, ok := counts.Fields("prompt_tokens_details")
	if !ok {
		return 0, false
	}
	if absent(details["cached_tokens"]) {
		return 0, true
	}
	return tokenCount(details["cached_tokens"])
}

func routerCost(raw jsontext.Value) (*big.Rat, bool) {
	if raw.Kind() != '0' {
		return nil, true
	}
	cost, ok := config.ParseAmount(string(raw))
	if !ok {
		return nil, true
	}
	return cost, cost.Sign() >= 0
}

func (client *openAIClient) TestKey(ctx context.Context) (KeyResult, error) {
	reply, err := client.sender.Send(ctx, client.request(http.MethodGet, nil))
	if err != nil {
		return KeyResult{}, err
	}
	if !successful(reply) {
		return rejectedKey(reply, standardStatus, client.label, client.id, client.key)
	}
	fields, ok := responseFields(reply.Body)
	if !ok {
		return KeyResult{}, airequests.UnreadableError(client.label)
	}
	if client.service == OpenAI {
		_, ok = fields.Text("id")
	} else {
		_, ok = fields.Fields("data")
	}
	if !ok {
		return KeyResult{}, airequests.UnreadableError(client.label)
	}
	return KeyResult{OK: true, Message: keySuccessMessage}, nil
}
