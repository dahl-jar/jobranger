package aiservices

import (
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

type ollamaAddress struct{ root, shown, basic string }

const ollamaTagsPath = "/api/tags"

var ollamaUserinfo = regexp.MustCompile("(?s)^([A-Za-z][A-Za-z0-9+.-]*:/+)?.*@")

func parseOllamaAddress(raw string) (ollamaAddress, error) {
	root, ok := config.OllamaRoot(raw)
	parsed, err := url.Parse(root)
	if !ok || err != nil {
		shown := ollamaUserinfo.ReplaceAllString(raw, "${1}")
		return ollamaAddress{}, &airequests.Error{Kind: airequests.Connection, Message: "ollama_url '" + shown + "' is not an http or https URL with a host"}
	}
	var basic string
	if parsed.User.String() != "" {
		password, _ := parsed.User.Password()
		credentials := parsed.User.Username() + ":" + password
		basic = "Basic " + base64.StdEncoding.EncodeToString([]byte(credentials))
	}
	parsed.User = nil
	root = parsed.String()
	return ollamaAddress{root: root, shown: root, basic: basic}, nil
}

func (address ollamaAddress) LogValue() slog.Value { return slog.StringValue(address.shown) }

func (address ollamaAddress) request(path string, body []byte) airequests.Request {
	request := airequests.Request{Method: http.MethodGet, URL: address.root + path, Header: make(http.Header), Body: body}
	if body != nil {
		request.Method = http.MethodPost
		request.Header.Set("Content-Type", jsonMediaType)
	}
	if address.basic != "" {
		request.Header.Set("Authorization", address.basic)
	}
	return request
}

func readOllamaTags(body []byte) ([]string, bool) {
	fields, ok := responseFields(body)
	if !ok {
		return nil, false
	}
	items, ok := jsonvalues.ReadItems(fields["models"])
	if !ok {
		return nil, false
	}
	names := make([]string, 0, len(items))
	for _, item := range items {
		model, ok := jsonvalues.ReadFields(item)
		if !ok {
			return nil, false
		}
		name, ok := model.Text("name")
		if !ok {
			return nil, false
		}
		names = append(names, name)
	}
	return names, true
}

func (address ollamaAddress) unavailable() string {
	return "No Ollama answered at " + address.shown + ". Start it with: ollama serve"
}

func ollamaFailure(reply airequests.Reply) *airequests.Error {
	reply.Body = nil
	return airequests.StatusError(reply, standardStatus, "")
}

func (address ollamaAddress) status(reply airequests.Reply) string {
	failure := ollamaFailure(reply)
	prefix := "Ollama at " + address.shown + " "
	switch failure.Kind {
	case airequests.Auth:
		return prefix + "refused the request (" + failure.Message + "). Check its access settings"
	case airequests.RateLimit:
		return prefix + "is limiting requests (" + failure.Message + "). Try again later"
	case airequests.BadRequest, airequests.NotFound:
		return prefix + "answered " + failure.Message + ". Check ollama_url"
	case airequests.Overloaded, airequests.Server, airequests.Connection:
		return prefix + "failed (" + failure.Message + "). Check the Ollama logs"
	}
	return address.unavailable()
}
