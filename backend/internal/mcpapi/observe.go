package mcpapi

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/telemetry"
)

// observe traces and times each message. The arguments and the answers are not
// recorded. https://opentelemetry.io/docs/specs/semconv/gen-ai/mcp/
func observe(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		// The client chooses the method, so only the known ones are named.
		name := "_OTHER"
		switch method {
		case "initialize", "ping", "tools/list", "tools/call", "notifications/initialized":
			name = method
		}
		attrs := []attribute.KeyValue{attribute.String("mcp.method.name", name)}
		// A tool that is not there ends with an error, and its name stays out.
		ctx, op := telemetry.Start(ctx, name, "", nil, trace.WithSpanKind(trace.SpanKindServer))
		res, err := next(ctx, method, req)
		failed := err
		if call, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && err == nil {
			attrs = append(attrs, attribute.String("gen_ai.tool.name", call.Name))
			op.SetName(name + " " + call.Name)
			if result, ok := res.(*mcp.CallToolResult); ok && result.IsError {
				failed = errTool
			}
		}
		op.SetAttributes(attrs...)
		op.Record(ctx, "mcp.server.operation.duration", failed, attrs...)
		return res, err
	}
}

var errTool = errors.New("the tool failed")
