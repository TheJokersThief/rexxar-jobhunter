package assess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/useragent"
)

type openAIProvider struct {
	client *http.Client
	config ProviderConfig
}

// NewOpenAI returns the Provider of an API that has the chat completions of
// OpenAI, such as Ollama. BaseURL ends before "/chat/completions".
func NewOpenAI(c ProviderConfig) Provider {
	return &openAIProvider{client: httpClient(c.Transport), config: c}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
}

func (p *openAIProvider) Assess(ctx context.Context, in Input) (Output, error) {
	out := Output{Model: p.config.Model}
	res, err := p.complete(ctx, in)
	if err != nil {
		return out, err
	}
	if res.Model != "" {
		out.Model = res.Model
	}
	out.InputTokens, out.OutputTokens = res.Usage.PromptTokens, res.Usage.CompletionTokens
	if len(res.Choices) == 0 {
		return out, errors.New("the answer is not valid: it has no choice")
	}
	choice := res.Choices[0]
	switch {
	case choice.Message.Refusal != "" || choice.FinishReason == "content_filter":
		return out, errors.New("the model refused to assess this Job")
	case choice.FinishReason == "length":
		return out, errors.New("the answer was cut off at the token limit")
	}
	return out, decode(choice.Message.Content, &out)
}

func (p *openAIProvider) request(ctx context.Context, in Input) (*http.Request, error) {
	prompt, err := userPrompt(in)
	if err != nil {
		return nil, err
	}
	endpoint, err := url.JoinPath(p.config.BaseURL, "chat/completions")
	if err != nil {
		return nil, errors.New("llm-base-url is not valid")
	}
	// OpenAI itself rejects the older name on its newer models.
	limit := "max_tokens"
	if u, err := url.Parse(endpoint); err == nil && u.Hostname() == "api.openai.com" {
		limit = "max_completion_tokens"
	}
	payload, err := json.Marshal(map[string]any{
		"model":    p.config.Model,
		limit:      maxOutputTokens,
		"messages": []chatMessage{{Role: "system", Content: systemPrompt}, {Role: "user", Content: prompt}},
		"response_format": map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "assessment", "strict": true, "schema": schema()},
		},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("llm-base-url is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", useragent.Value)
	if p.config.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.config.APIKey)
	}
	return req, nil
}

func (p *openAIProvider) complete(ctx context.Context, in Input) (chatResponse, error) {
	var out chatResponse
	req, err := p.request(ctx, in)
	if err != nil {
		return out, err
	}
	res, err := p.client.Do(req)
	if err != nil {
		return out, errors.New("the call to the provider failed")
	}
	defer func() { _ = res.Body.Close() }()
	// The body of an error is not read, because it can repeat the request.
	if res.StatusCode != http.StatusOK {
		return out, fmt.Errorf("the provider answered HTTP %d", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		if errors.Is(err, errTooLarge) {
			return out, errTooLarge
		}
		return out, errors.New("the answer is not valid JSON")
	}
	return out, nil
}
