package aiservices

import (
	"encoding/json/jsontext"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const (
	modelsPath        = "/models"
	jsonMediaType     = "application/json"
	maxOutputTokens   = 4096
	tokenLimit        = 1_000_000_000
	lowEffort         = "low"
	keySuccessMessage = "Key works"
	bearerPrefix      = "Bearer "
)

func successful(reply airequests.Reply) bool {
	return reply.Status >= http.StatusOK && reply.Status < http.StatusMultipleChoices
}

func responseFields(body []byte) (jsonvalues.Fields, bool) {
	document, ok := jsonvalues.ReadDocument(body)
	if !ok {
		return nil, false
	}
	return jsonvalues.ReadFields(document)
}

func pathSegment(id string) string {
	return strings.ReplaceAll(url.QueryEscape(id), "+", "%20")
}

func absent(raw jsontext.Value) bool {
	return len(raw) == 0 || raw.Kind() == 'n'
}

func tokenCount(raw jsontext.Value) (int64, bool) {
	if raw.Kind() != '0' {
		return 0, false
	}
	count, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || count < 0 || count > tokenLimit {
		return 0, false
	}
	return count, true
}

func schemaObject(schema []byte) error {
	value := jsontext.Value(schema)
	if value.Kind() != '{' || !value.IsValid(jsontext.AllowDuplicateNames(true)) {
		return &airequests.Error{Kind: airequests.BadRequest, Message: "invalid schema"}
	}
	return nil
}
