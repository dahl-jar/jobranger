package aiservices

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"slices"
	"strings"
	"unicode/utf16"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

const (
	ollamaUnitsPerToken = 2
	ollamaDefaultTag    = ":latest"
)

type ollamaClient struct {
	address   ollamaAddress
	id        string
	sender    *airequests.Client
	limitLock chan struct{}
	limit     int64
}

func newOllama(id, address string, requests func() *airequests.Client) (Client, error) {
	parsed, err := parseOllamaAddress(address)
	if err != nil {
		return nil, &SetupError{Message: err.Error()}
	}
	const concurrentLookups = 1
	return &ollamaClient{address: parsed, id: id, sender: requests(), limitLock: make(chan struct{}, concurrentLookups)}, nil
}

func (client *ollamaClient) send(ctx context.Context, path string, body []byte) (airequests.Reply, error) {
	request := client.address.request(path, body)
	request.Header.Set("Accept", jsonMediaType)
	return client.sender.Send(ctx, request)
}

func (client *ollamaClient) Classify(ctx context.Context, prompt Prompt) (Reply, error) {
	if err := schemaObject(prompt.Schema); err != nil {
		return Reply{}, err
	}
	size, err := client.contextSize(ctx, prompt)
	if err != nil {
		return Reply{}, err
	}
	body, err := client.chatBody(prompt, size)
	if err != nil {
		return Reply{}, err
	}
	reply, err := client.send(ctx, "/api/chat", body)
	if err != nil {
		return Reply{}, err
	}
	if !successful(reply) {
		return Reply{}, ollamaFailure(reply)
	}
	return readOllamaReply(reply.Body)
}

func (client *ollamaClient) contextSize(ctx context.Context, prompt Prompt) (int64, error) {
	size := (ollamaUnits(prompt.System)+ollamaUnits(prompt.User))/ollamaUnitsPerToken + maxOutputTokens
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case client.limitLock <- struct{}{}:
		defer func() { <-client.limitLock }()
	}
	if client.limit > 0 {
		return min(size, client.limit), nil
	}
	body, err := json.Marshal(struct {
		Model string `json:"model"`
	}{client.id})
	if err != nil {
		return 0, err
	}
	reply, err := client.send(ctx, "/api/show", body)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil || !successful(reply) {
		return size, nil
	}
	limit, ok := ollamaLimit(reply.Body)
	if !ok {
		return size, nil
	}
	client.limit = limit
	return min(size, limit), nil
}

func ollamaUnits(text string) int64 {
	var units int64
	for _, character := range text {
		units += int64(utf16.RuneLen(character))
	}
	return units
}

func ollamaLimit(body []byte) (int64, bool) {
	fields, ok := responseFields(body)
	if !ok {
		return 0, false
	}
	info, ok := fields.Fields("model_info")
	if !ok {
		return 0, false
	}
	architecture, ok := info.Text("general.architecture")
	if !ok || architecture == "" {
		return 0, false
	}
	limit, ok := tokenCount(info[architecture+".context_length"])
	return limit, ok && limit > 0
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (client *ollamaClient) chatBody(prompt Prompt, size int64) ([]byte, error) {
	chat := struct {
		Model    string          `json:"model"`
		Messages []ollamaMessage `json:"messages"`
		Stream   bool            `json:"stream"`
		Format   jsontext.Value  `json:"format"`
		Truncate bool            `json:"truncate"`
		Shift    bool            `json:"shift"`
		Options  struct {
			Temperature int   `json:"temperature"`
			Context     int64 `json:"num_ctx"`
			Predict     int   `json:"num_predict"`
		} `json:"options"`
	}{
		Model:    client.id,
		Messages: []ollamaMessage{{Role: "system", Content: prompt.System}, {Role: "user", Content: prompt.User}},
		Format:   prompt.Schema,
	}
	chat.Options.Context = size
	chat.Options.Predict = maxOutputTokens
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	const escapeHTML = false
	encoder.SetEscapeHTML(escapeHTML)
	if err := encoder.Encode(chat); err != nil {
		return nil, err
	}
	body := bytes.TrimSpace(buffer.Bytes())
	format := []byte(`,"format":`)
	start := bytes.Index(body, format) + len(format)
	end := bytes.LastIndex(body, []byte(`,"truncate":`))
	if !bytes.Equal(body[start:end], chat.Format) {
		body = slices.Replace(body, start, end, chat.Format...)
	}
	return body, nil
}

func readOllamaReply(body []byte) (Reply, error) {
	label, _ := serviceLabel(Ollama)
	fields, ok := responseFields(body)
	if !ok {
		return Reply{}, airequests.UnreadableError(label)
	}
	message, _ := fields.Fields("message")
	text, ok := message.Text("content")
	input, hasInput, validInput := ollamaCount(fields["prompt_eval_count"])
	output, hasOutput, validOutput := ollamaCount(fields["eval_count"])
	if !ok || !validInput || !validOutput {
		return Reply{}, airequests.UnreadableError(label)
	}
	reply := Reply{Text: text, Stop: Done}
	if reason, _ := fields.Text("done_reason"); reason == "length" {
		reply.Stop = Truncated
	}
	if hasInput && hasOutput {
		reply.Usage = &Usage{Input: input, Output: output}
	}
	return reply, nil
}

func ollamaCount(raw jsontext.Value) (value int64, present, valid bool) {
	if absent(raw) {
		return 0, false, true
	}
	count, ok := tokenCount(raw)
	return count, true, ok
}

func (client *ollamaClient) unavailable() (KeyResult, error) {
	return KeyResult{Message: client.address.unavailable()}, nil
}

func (client *ollamaClient) TestKey(ctx context.Context) (KeyResult, error) {
	reply, err := client.send(ctx, ollamaTagsPath, nil)
	if ctx.Err() != nil {
		return KeyResult{}, ctx.Err()
	}
	if err != nil {
		return client.unavailable()
	}
	if !successful(reply) {
		return KeyResult{Message: client.address.status(reply)}, nil
	}
	names, ok := readOllamaTags(reply.Body)
	if !ok {
		return client.unavailable()
	}
	id := client.id
	last := id[strings.LastIndexByte(id, '/')+1:]
	if slices.Contains(names, id) || !strings.Contains(last, ":") && slices.Contains(names, id+ollamaDefaultTag) {
		return KeyResult{OK: true, Message: "Ollama has " + id}, nil
	}
	return KeyResult{Message: "Ollama has no model named " + id + ". Pull it with: ollama pull " + id}, nil
}
