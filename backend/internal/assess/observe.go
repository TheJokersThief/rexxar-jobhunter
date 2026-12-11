package assess

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

// call asks the Provider, as the semantic conventions of generative AI say. The
// prompt and the answer are not recorded.
// https://opentelemetry.io/docs/specs/semconv/gen-ai/
func (s *Service) call(ctx context.Context, in Input) (Output, error) {
	provider, model, _ := strings.Cut(s.ModelKey, "/")
	// claude is the command of Anthropic.
	if provider == "claude-cli" {
		provider = "anthropic"
	}
	attrs := []attribute.KeyValue{
		attribute.String("gen_ai.operation.name", "chat"),
		attribute.String("gen_ai.provider.name", provider),
		attribute.String("gen_ai.request.model", model),
	}
	ctx, op := telemetry.Start(ctx, "chat "+model, "gen_ai.client.operation.duration", attrs,
		trace.WithSpanKind(trace.SpanKindClient))
	out, err := s.Provider.Assess(ctx, in)
	op.SetAttributes(
		attribute.String("gen_ai.response.model", out.Model),
		attribute.Int64("gen_ai.usage.input_tokens", out.InputTokens),
		attribute.Int64("gen_ai.usage.output_tokens", out.OutputTokens),
	)
	op.Done(ctx, err)

	if tokens, merr := otel.Meter(telemetry.Scope).Int64Histogram("gen_ai.client.token.usage",
		metric.WithUnit("{token}"),
		metric.WithExplicitBucketBoundaries(1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144)); merr == nil {
		record := func(kind string, n int64) {
			all := append(attrs[:len(attrs):len(attrs)], attribute.String("gen_ai.token.type", kind))
			tokens.Record(context.WithoutCancel(ctx), n, metric.WithAttributes(all...))
		}
		record("input", out.InputTokens)
		record("output", out.OutputTokens)
	}
	return out, err
}
