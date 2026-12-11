package assess

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/useragent"
)

// The models that accept server-side refusal fallbacks.
var fallbackModels = []string{
	"claude-opus-5-5", "claude-opus-5", "claude-fable-5-1", "claude-fable-5-2", "claude-sonnet-5-5",
}

// The models that accept the effort setting. An older one rejects the request.
var effortModels = []string{
	"claude-fable-5-2", "claude-mythos-5-2", "claude-fable-5-1", "claude-mythos-5-1", "claude-fable-5", "claude-mythos-5",
	"claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5", "claude-sonnet-5", "claude-haiku-5-5",
	"claude-opus-4-8", "claude-opus-4-7", "claude-opus-4-6", "claude-sonnet-4-6",
	"claude-opus-4-5", "claude-opus-4-5-20251101",
}

type anthropicProvider struct {
	client    anthropic.Client
	model     string
	fallbacks bool
}

// NewAnthropic returns the Provider of the Anthropic Messages API.
func NewAnthropic(c ProviderConfig) Provider {
	// Only the settings of this server count, not the ANTHROPIC_ variables.
	options := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		option.WithHTTPClient(httpClient(c.Transport)),
		// The queue retries. A retry in here would pay for the same work again.
		option.WithMaxRetries(0),
		option.WithHeader("User-Agent", useragent.Value),
	}
	if c.APIKey != "" {
		options = append(options, option.WithAPIKey(c.APIKey))
	}
	if c.BaseURL != "" {
		options = append(options, option.WithBaseURL(c.BaseURL))
	}
	return &anthropicProvider{
		client: anthropic.NewClient(options...),
		model:  c.Model,
		// Another endpoint may not know the field.
		fallbacks: c.BaseURL == "" && slices.Contains(fallbackModels, c.Model),
	}
}

func (p *anthropicProvider) Assess(ctx context.Context, in Input) (Output, error) {
	out := Output{Model: p.model}
	prompt, err := userPrompt(in)
	if err != nil {
		return out, err
	}
	params := anthropic.BetaMessageNewParams{
		Model:     p.model,
		MaxTokens: maxOutputTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(prompt)),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Format: anthropic.BetaJSONOutputFormatParam{Schema: schema()},
		},
	}
	if slices.Contains(effortModels, p.model) {
		params.OutputConfig.Effort = anthropic.BetaOutputConfigEffortMedium
	}
	if p.fallbacks {
		params.Fallbacks = anthropic.BetaFallbacksParamUnion{OfDefault: "default"}
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	msg, err := p.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return out, providerError(err)
	}
	out.Model = msg.Model
	out.InputTokens, out.OutputTokens = tokens(msg.Usage)

	switch msg.StopReason {
	case anthropic.BetaStopReasonEndTurn:
	case anthropic.BetaStopReasonRefusal:
		return out, errors.New("the model refused to assess this Job")
	case anthropic.BetaStopReasonMaxTokens:
		return out, errors.New("the answer was cut off at the token limit")
	default:
		return out, errors.New("the model stopped without a complete answer")
	}
	var answer strings.Builder
	for _, block := range msg.Content {
		switch block.Type {
		// What came before a fallback is of the model that refused.
		case "fallback":
			answer.Reset()
		case "text":
			answer.WriteString(block.Text)
		}
	}
	return out, decode(answer.String(), &out)
}

// tokens adds up all attempts of a call, which a fallback makes more than one.
func tokens(u anthropic.BetaUsage) (input, output int64) {
	if len(u.Iterations) == 0 {
		return u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens, u.OutputTokens
	}
	for _, i := range u.Iterations {
		input += i.InputTokens + i.CacheCreationInputTokens + i.CacheReadInputTokens
		output += i.OutputTokens
	}
	return input, output
}

// providerError leaves the response body out, which can repeat the request.
func providerError(err error) error {
	var status *anthropic.Error
	if errors.As(err, &status) {
		return fmt.Errorf("the provider answered HTTP %d", status.StatusCode)
	}
	if errors.Is(err, errTooLarge) {
		return errTooLarge
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("the provider did not answer in time")
	}
	return errors.New("the call to the provider failed")
}
