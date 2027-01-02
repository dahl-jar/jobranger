package aiservices

import (
	"context"
	"math/big"
)

const (
	Anthropic  = "anthropic"
	OpenAI     = "openai"
	OpenRouter = "openrouter"
	Ollama     = "ollama"
)

type Prompt struct {
	System, User string
	Schema       []byte
}

type Stop int

const (
	Done Stop = iota + 1
	Truncated
	Refusal
)

func (stop Stop) String() string {
	switch stop {
	case Done:
		return "Done"
	case Truncated:
		return "Truncated"
	case Refusal:
		return "Refusal"
	default:
		return "Unknown"
	}
}

type Usage struct {
	Input, CacheWrite5m, CacheWrite1h, CacheRead, Output int64
}

type Reply struct {
	Text            string
	Stop            Stop
	Usage           *Usage
	ReportedCostUSD *big.Rat
}

type KeyResult struct {
	OK      bool
	Message string
}

type Client interface {
	Classify(ctx context.Context, prompt Prompt) (Reply, error)
	TestKey(ctx context.Context) (KeyResult, error)
}
