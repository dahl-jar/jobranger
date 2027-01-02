package aiservices

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"

	aiprices "github.com/dahl-jar/jobranger/cli/internal/ai-prices"
	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

type Listed struct {
	ID, Name                    string
	InputPerMtok, OutputPerMtok *big.Rat
	Batch                       bool
}

const (
	anthropicListURL = anthropicURL + modelsPath
	afterQuery       = "?after_id="
	pageLimit        = 100
	listLimit        = 10_000
	openAIListURL    = openAIURL + modelsPath
	routerListURL    = openRouterURL + modelsPath + "?supported_parameters=structured_outputs"
)

type listSource struct {
	service, label, target, key string
	request                     airequests.Request
	entries                     int
	seen                        map[string]bool
}

func List(ctx context.Context, setup Setup) ([]Listed, error) {
	source, err := sourceFor(setup)
	if err != nil {
		return nil, err
	}
	setup.Retries = 0
	client := setup.requests()
	var choices []Listed
	source.seen = make(map[string]bool)
	for range pageLimit {
		body, err := source.fetch(ctx, client)
		if err != nil {
			return nil, err
		}
		var next *string
		choices, next, err = source.page(body, choices)
		if err != nil {
			return nil, err
		}
		if next == nil {
			break
		}
		source.request.URL = anthropicListURL + afterQuery + pathSegment(*next)
	}
	slices.SortStableFunc(choices, byPrice)
	return choices, nil
}

func sourceFor(setup Setup) (listSource, error) {
	service := setup.Settings.Provider
	label, ok := serviceLabel(service)
	if !ok {
		return listSource{}, &SetupError{Message: "provider has no model list"}
	}
	source := listSource{service: service, label: label}
	source.request.Method = http.MethodGet
	switch service {
	case Ollama:
		address, err := parseOllamaAddress(setup.Settings.OllamaURL)
		if err != nil {
			return listSource{}, err
		}
		source.target = address.shown
		source.request = address.request(ollamaTagsPath, nil)
	case OpenRouter:
		source.target = openRouterURL
		source.request.URL = routerListURL
	default:
		key, err := setup.savedKey()
		if err != nil {
			return listSource{}, &airequests.Error{Kind: airequests.Auth, Message: err.Error()}
		}
		source.key = key
		if service == Anthropic {
			source.request.URL = anthropicListURL
			source.request.Header = anthropicHeaders(key)
		} else {
			source.request.URL = openAIListURL
			source.request.Header = http.Header{"Authorization": {bearerPrefix + key}}
		}
	}
	return source, nil
}

func (source listSource) fetch(ctx context.Context, client *airequests.Client) ([]byte, error) {
	reply, err := client.Send(ctx, source.request)
	if err != nil {
		failure, ok := errors.AsType[*airequests.Error](err)
		if !ok || failure.Kind != airequests.Connection {
			return nil, err
		}
		switch source.service {
		case OpenRouter:
			failure.Message = "Could not reach " + source.label + " at " + source.target
		case Ollama:
			failure.Message = ollamaAddress{shown: source.target}.unavailable()
		}
		return nil, failure
	}
	if successful(reply) {
		return reply.Body, nil
	}
	if source.key == "" {
		reply.Body = nil
	}
	failure := airequests.StatusError(reply, source.service == Anthropic, source.key)
	if source.key == "" && failure.Kind != airequests.Auth {
		failure.Message = fmt.Sprintf("%s at %s answered HTTP %d", source.label, source.target, reply.Status)
	}
	return nil, failure
}

func (source listSource) unreadable() error {
	switch source.service {
	case OpenRouter:
		return &airequests.Error{Kind: airequests.Server, Message: source.label + " sent a model list jobranger could not read"}
	case Ollama:
		return &airequests.Error{Kind: airequests.Server, Message: source.target + " answered, but not with an Ollama model list. Check ollama_url"}
	default:
		return airequests.UnreadableError(source.label)
	}
}

func (source *listSource) page(body []byte, choices []Listed) ([]Listed, *string, error) {
	if source.service == Ollama {
		return source.ollamaPage(body, choices)
	}
	fields, ok := responseFields(body)
	if !ok {
		return nil, nil, source.unreadable()
	}
	items, ok := jsonvalues.ReadItems(fields["data"])
	if !ok || len(items) > listLimit-source.entries {
		return nil, nil, source.unreadable()
	}
	source.entries += len(items)
	choices, err := source.appendChoices(choices, items)
	if err != nil {
		return nil, nil, err
	}
	if source.service != Anthropic {
		return choices, nil, nil
	}
	next, ok := source.nextPage(fields)
	if !ok {
		return nil, nil, source.unreadable()
	}
	return choices, next, nil
}

func (source listSource) appendChoices(choices []Listed, items []jsontext.Value) ([]Listed, error) {
	for _, item := range items {
		entry, ok := jsonvalues.ReadFields(item)
		if !ok && source.service != OpenRouter {
			return nil, source.unreadable()
		}
		choice, include, err := source.choice(entry)
		if err != nil {
			return nil, err
		}
		if include {
			choices = append(choices, choice)
		}
	}
	return choices, nil
}

func (source listSource) ollamaPage(body []byte, choices []Listed) ([]Listed, *string, error) {
	names, ok := readOllamaTags(body)
	if !ok || len(names) > listLimit-len(choices) {
		return nil, nil, source.unreadable()
	}
	for _, name := range names {
		choices = append(choices, Listed{ID: name, Name: name, InputPerMtok: new(big.Rat), OutputPerMtok: new(big.Rat)})
	}
	return choices, nil, nil
}

func (source *listSource) nextPage(fields jsonvalues.Fields) (id *string, ok bool) {
	last, valid := optionalText(fields, "last_id")
	if !valid || last != nil && source.seen[*last] {
		return nil, false
	}
	if last != nil {
		source.seen[*last] = true
	}
	more := fields["has_more"].Kind()
	if more != 0 && more != 'n' && more != 'f' && more != 't' {
		return nil, false
	}
	if more != 't' {
		return nil, true
	}
	return last, true
}

func optionalText(fields jsonvalues.Fields, name string) (*string, bool) {
	if absent(fields[name]) {
		return nil, true
	}
	text, ok := fields.Text(name)
	return &text, ok
}

func (source listSource) choice(fields jsonvalues.Fields) (Listed, bool, error) {
	if source.service == OpenRouter {
		choice, include := routerChoice(fields)
		return choice, include, nil
	}
	id, ok := fields.Text("id")
	if !ok {
		return Listed{}, false, source.unreadable()
	}
	name := id
	if source.service == Anthropic {
		name, ok = fields.Text("display_name")
		lifecycle, valid := optionalText(fields, "lifecycle")
		if !ok || !valid {
			return Listed{}, false, source.unreadable()
		}
		if lifecycle != nil && *lifecycle != "active" {
			return Listed{}, false, nil
		}
	} else if !isChatID(id) {
		return Listed{}, false, nil
	}
	choice := Listed{ID: id, Name: name, Batch: true}
	if spec, found := aiprices.SpecFor(source.service, id, nil); found {
		choice.InputPerMtok = spec.Prices.Input
		choice.OutputPerMtok = spec.Prices.Output
	}
	return choice, true, nil
}

func isChatID(id string) bool {
	if !strings.HasPrefix(id, "gpt-") {
		return false
	}
	for _, excluded := range []string{"audio", "realtime", "transcribe", "tts", "image", "search"} {
		if strings.Contains(id, excluded) {
			return false
		}
	}
	return true
}

func routerChoice(fields jsonvalues.Fields) (Listed, bool) {
	id, ok := fields.FilledText("id")
	if !ok {
		return Listed{}, false
	}
	name, valid := optionalText(fields, "name")
	if !valid {
		return Listed{}, false
	}
	choice := Listed{ID: id, Name: id}
	if name != nil && *name != "" {
		choice.Name = *name
	}
	if pricing, ok := fields.Fields("pricing"); ok {
		input, output := tokenPrice(pricing["prompt"]), tokenPrice(pricing["completion"])
		if input != nil && output != nil {
			choice.InputPerMtok, choice.OutputPerMtok = input, output
		}
	}
	return choice, true
}

func tokenPrice(raw jsontext.Value) *big.Rat {
	text := string(raw)
	if raw.Kind() == '"' {
		var ok bool
		text, ok = jsonvalues.ReadString(raw)
		if !ok {
			return nil
		}
	}
	amount, ok := config.ParseAmount(text)
	if !ok || amount.Sign() < 0 || amount.Cmp(big.NewRat(1, 1)) > 0 {
		return nil
	}
	amount.Mul(amount, big.NewRat(aiprices.TokensPerMillion, 1))
	return new(big.Rat).SetFrac(aiprices.MicroUSD(amount), big.NewInt(aiprices.MicrosPerUSD))
}

func byPrice(left, right Listed) int {
	switch {
	case left.InputPerMtok == nil && right.InputPerMtok == nil:
		return 0
	case left.InputPerMtok == nil:
		return 1
	case right.InputPerMtok == nil:
		return -1
	default:
		return left.InputPerMtok.Cmp(right.InputPerMtok)
	}
}
