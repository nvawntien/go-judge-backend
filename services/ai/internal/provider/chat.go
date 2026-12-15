package provider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	chatTimeout     = 15 * time.Second
	maxChatResponse = 1 << 20
	chatMaxTokens   = 400
	chatTemperature = 0.2
)

// answerFormat is the strict structured-output contract shared by OpenAI and
// OpenRouter: exactly three required fields and no others.
var answerFormat = map[string]any{
	"type": "json_schema",
	"json_schema": map[string]any{
		"name":   "learning_answer",
		"strict": true,
		"schema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"answer":          map[string]any{"type": "string"},
				"citations":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"recommendations": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			},
			"required":             []string{"answer", "citations", "recommendations"},
			"additionalProperties": false,
		},
	},
}

// Complete asks the chat model for a structured answer and returns the raw
// message content unchanged; the caller owns parsing and validating it. It fails
// closed: a completion that did not end normally, was refused or filtered, or
// has blank content is an error, never partial text.
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	var res struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   string            `json:"content"`
				Refusal   string            `json:"refusal"`
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	body := map[string]any{
		"model": c.chatModel, "temperature": chatTemperature, "max_tokens": chatMaxTokens,
		"response_format": answerFormat,
		"messages":        []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
	}
	if err := c.post(ctx, "/chat/completions", chatTimeout, maxChatResponse, body, &res); err != nil {
		return "", err
	}
	if len(res.Choices) == 0 {
		return "", errors.New(errPrefix + "empty completion")
	}
	choice := res.Choices[0]
	switch {
	case strings.TrimSpace(choice.Message.Refusal) != "":
		return "", errors.New(errPrefix + "refused completion")
	case choice.FinishReason == "length":
		return "", errors.New(errPrefix + "truncated completion")
	case choice.FinishReason == "content_filter":
		return "", errors.New(errPrefix + "blocked completion")
	case choice.FinishReason != "stop" || len(choice.Message.ToolCalls) > 0:
		return "", errors.New(errPrefix + "unfinished completion")
	case strings.TrimSpace(choice.Message.Content) == "":
		return "", errors.New(errPrefix + "empty completion")
	}
	return choice.Message.Content, nil
}
