# Telemetry

The server can send traces, metrics and logs with [OpenTelemetry](https://opentelemetry.io/docs/). It is off by default.

## Steps

### Send to a collector

1. Start a collector that accepts OTLP, for example on this computer on port 4318.
2. Start the server:

```sh
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 rexxar-server -telemetry
```

3. Open the app. Traces appear in the collector after a few seconds, and metrics after at most 60 seconds.

## Reference

### Variables

Telemetry is on with `-telemetry` or `REXXAR_TELEMETRY=true`. The standard [OpenTelemetry variables](https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/) set the rest. These are the usual ones:

| Variable                      | Contents                                                       |
| ----------------------------- | -------------------------------------------------------------- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | The collector. Without an endpoint, the server sends nothing.  |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` (default) or `grpc`.                           |
| `OTEL_EXPORTER_OTLP_HEADERS`  | Headers for the collector, for example a key.                  |
| `OTEL_SERVICE_NAME`           | Default: `rexxar`.                                             |
| `OTEL_RESOURCE_ATTRIBUTES`    | More attributes of the service.                                |
| `OTEL_TRACES_SAMPLER`         | The sampler. Default: all traces.                              |
| `OTEL_TRACES_EXPORTER`        | `none` turns off traces. `_METRICS_` and `_LOGS_` do the same. |
| `OTEL_SDK_DISABLED`           | `true` turns off all signals.                                  |

An endpoint for one signal, such as `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, sends that signal only.

### Signals

| Part               | Spans                                    | Metrics                                                              |
| ------------------ | ---------------------------------------- | -------------------------------------------------------------------- |
| Incoming requests  | HTTP, Connect call, MCP tool             | `http.server.request.duration`, `rpc.server.*`, `mcp.server.*`       |
| Database           | The statement, with `?` for each value   | `db.client.operation.duration`                                       |
| Queue              | `process <kind>`                         | `messaging.process.duration`, `rexxar.queue.depth` and `.oldest_age` |
| Job boards         | `poll board`, `poll detail`, the request | `rexxar.poll.duration`, `http.client.request.duration`               |
| Jobs               | `normalize`, `cluster jobs`              | `rexxar.normalize.duration`, `rexxar.cluster.duration`               |
| Embeddings and LLM | `embeddings`, `chat <model>`             | `gen_ai.client.operation.duration`, `gen_ai.client.token.usage`      |
| Backups            | `backup`                                 | `rexxar.backup.duration`                                             |
| Go runtime         |                                          | `go.*`                                                               |

## How it works

A signal never has the text of a Job, your Goals, a prompt, an answer, the arguments of an MCP tool, a token, a key or a query string. An error shows only its type.

A span or a metric for a job board has the name of the board system and the slug of the Company.

On stdout, each log line of a traced operation also has `trace_id` and `span_id`. The exported logs have fewer attributes than stdout: the server removes each attribute that is not on a fixed list. The text of a message from a library is not exported.

A queue span links to the span that queued the work. The server keeps this link in memory, so work from before a restart has no link.

The server sends no trace headers to job boards or to the LLM. It does not give the `OTEL_` variables to `claude`.

If the collector does not answer, the server continues to run and drops data. It writes a warning to stdout at most once a minute. When the server stops, it waits at most five seconds to send the data that is left.
