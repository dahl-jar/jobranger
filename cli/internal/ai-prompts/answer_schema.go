package aiprompts

import (
	_ "embed"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

//go:embed answer_anthropic.json
var anthropicAnswer string

//go:embed answer_openai.json
var openAIEnvelope string

var openAIAnswer = openAISchema()

func Schema(service string) []byte {
	switch service {
	case "anthropic":
		return []byte(anthropicAnswer)
	case "openai", "openrouter", "ollama":
		return []byte(openAIAnswer)
	default:
		return nil
	}
}

func openAISchema() string {
	const invalidSchema = "invalid embedded OpenAI schema"
	document, ok := jsonvalues.ReadDocument([]byte(openAIEnvelope))
	if !ok {
		panic(invalidSchema)
	}
	envelope, ok := jsonvalues.ReadFields(document)
	if !ok {
		panic(invalidSchema)
	}
	fields, ok := envelope.Fields("json_schema")
	if !ok || fields["schema"].Kind() != '{' {
		panic(invalidSchema)
	}
	return string(fields["schema"])
}
