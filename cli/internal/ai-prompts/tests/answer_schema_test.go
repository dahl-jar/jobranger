package aipromptstests

import (
	"encoding/json"
	"testing"

	aiprompts "github.com/dahl-jar/jobranger/cli/internal/ai-prompts"
)

func TestShouldChooseAnswerSchema(t *testing.T) {
	t.Parallel()
	var envelope struct {
		JSONSchema struct {
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	}
	if err := json.Unmarshal([]byte(goldenText(t, "Schemas/openai.json")), &envelope); err != nil {
		t.Fatal(err)
	}
	openAI := string(envelope.JSONSchema.Schema)
	for service, want := range map[string]string{
		"anthropic":  goldenText(t, "Schemas/anthropic.json"),
		"openai":     openAI,
		"openrouter": openAI,
		"ollama":     openAI,
	} {
		t.Run("should select schema for "+service, func(t *testing.T) {
			t.Parallel()

			schema := aiprompts.Schema(service)

			if string(schema) != want {
				t.Fatalf("%s schema differs from saved schema", service)
			}
			schema[0] = '!'

			fresh := aiprompts.Schema(service)

			if string(fresh) != want {
				t.Errorf("%s schema changed after caller edit", service)
			}
		})
	}
}

func TestShouldRejectUnknownServices(t *testing.T) {
	t.Parallel()
	for _, service := range []string{"unknown", "Anthropic", ""} {
		t.Run("should reject "+service, func(t *testing.T) {
			t.Parallel()

			schema := aiprompts.Schema(service)

			if schema != nil {
				t.Errorf("got schema for unsupported service %q", service)
			}
		})
	}
}
