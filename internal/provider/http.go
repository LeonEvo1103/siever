package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type remote struct {
	Config
	base, key string
	client    *http.Client
}

func (p *remote) Complete(ctx context.Context, req Request) (json.RawMessage, error) {
	endpoint := p.base + "/chat/completions"
	payload := map[string]any{
		"model":    p.Model,
		"messages": []map[string]string{{"role": "user", "content": req.Prompt}},
	}
	switch p.Name {
	case "anthropic":
		endpoint = strings.TrimSuffix(p.base, "/v1") + "/v1/messages"
		payload["max_tokens"] = 8192
	case "openai", "openrouter":
		payload["response_format"] = map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": req.Name, "strict": true, "schema": req.Schema},
		}
		if p.Name == "openai" && p.Reasoning != "" {
			payload["reasoning_effort"] = p.Reasoning
		}
	default:
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("invalid %s endpoint", p.Name)
	}
	r.Header.Set("Content-Type", "application/json")
	if p.Name == "anthropic" {
		r.Header.Set("x-api-key", p.key)
		r.Header.Set("anthropic-version", "2023-06-01")
	} else if p.key != "" {
		r.Header.Set("Authorization", "Bearer "+p.key)
	}

	resp, err := p.client.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%s request: %w", p.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Error bodies can echo prompts, tokens or other confidential material.
		return nil, fmt.Errorf("%s returned HTTP %d", p.Name, resp.StatusCode)
	}
	var reply struct {
		Usage *struct {
			Usage
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
		}
		Choices []struct{ Message struct{ Content string } }
		Content []struct{ Type, Text string }
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&reply); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", p.Name, err)
	}
	if u := reply.Usage; u != nil {
		record(ctx, &Usage{max(u.Prompt, u.InputTokens), max(u.Completion, u.OutputTokens)})
	}
	if p.Name == "anthropic" {
		var text strings.Builder
		for _, part := range reply.Content {
			if part.Type == "text" {
				text.WriteString(part.Text)
			}
		}
		if text.Len() > 0 {
			return json.RawMessage(text.String()), nil
		}
	} else if len(reply.Choices) > 0 && reply.Choices[0].Message.Content != "" {
		return json.RawMessage(reply.Choices[0].Message.Content), nil
	}
	return nil, errors.New("empty model response or refusal")
}
