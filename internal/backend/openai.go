package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAI is an OpenAI-compatible chat completions client
// (OpenAI, OpenRouter, Groq, Ollama, LM Studio, ...).
type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatReq struct {
	Model          string            `json:"model"`
	Messages       []chatMsg         `json:"messages"`
	Temperature    float64           `json:"temperature"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
}

type chatResp struct {
	Choices []struct {
		Message chatMsg `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Complete runs one call; retries once on invalid JSON.
func (o *OpenAI) Complete(ctx context.Context, req Request) (*Result, error) {
	msgs := []chatMsg{
		{Role: "system", Content: SystemPrompt(req)},
		{Role: "user", Content: UserPrompt(req)},
	}
	var lastErr error
	for range 2 {
		text, err := o.chat(ctx, msgs)
		if err != nil {
			return nil, err
		}
		r, err := ParseResult(text)
		if err == nil {
			return r, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (o *OpenAI) chat(ctx context.Context, msgs []chatMsg) (string, error) {
	body, _ := json.Marshal(chatReq{
		Model:          o.Model,
		Messages:       msgs,
		ResponseFormat: map[string]string{"type": "json_object"},
	})
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(o.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	hreq.Header.Set("Content-Type", "application/json")
	if o.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+o.APIKey)
	}
	hc := o.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := hc.Do(hreq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var cr chatResp
	_ = json.Unmarshal(raw, &cr)
	if resp.StatusCode != http.StatusOK {
		if cr.Error != nil {
			return "", fmt.Errorf("provider: %s", cr.Error.Message)
		}
		return "", fmt.Errorf("provider: HTTP %d: %.300s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("provider: empty response")
	}
	return cr.Choices[0].Message.Content, nil
}
