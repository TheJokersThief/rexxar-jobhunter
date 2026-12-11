import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { Anchor, Text, Title } from "@mantine/core";
import { Link, useSearchParams } from "react-router";
import { milliseconds, shortDuration } from "./duration";
import {
  type Attribute,
  type LogRecord,
  type Span,
  TelemetryService,
} from "./gen/rexxar/telemetry/v1/telemetry_pb";
import { QueryState } from "./QueryState";

// The spans in the order of the tree, each with its depth.
function tree(spans: Span[]) {
  const ids = new Set(spans.map((s) => s.spanId));
  const children = new Map<string, Span[]>();
  for (const span of spans) {
    // A span whose parent is not stored is at the top.
    const parent = ids.has(span.parentSpanId) ? span.parentSpanId : "";
    children.set(parent, [...(children.get(parent) ?? []), span]);
  }
  const out: { span: Span; depth: number }[] = [];
  const add = (parent: string, depth: number) => {
    for (const span of children.get(parent) ?? []) {
      out.push({ span, depth });
      add(span.spanId, depth + 1);
    }
  };
  add("", 0);
  return out;
}

function Attributes({ attributes }: { attributes: Attribute[] }) {
  return (
    <dl className="attributes">
      {attributes.map((a) => (
        <div key={`${a.key} ${a.value}`}>
          <dt>{a.key}</dt>
          <dd>{a.value}</dd>
        </div>
      ))}
    </dl>
  );
}

function Logs({ logs }: { logs: LogRecord[] }) {
  return logs.map((log, i) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: a record has no id, and the list does not change
    <div key={i} className="log">
      <Text size="xs" span c={log.severity === "ERROR" ? "red" : "dimmed"}>
        {log.severity} {log.time && timestampDate(log.time).toLocaleTimeString()}
      </Text>{" "}
      <Text size="xs" span>
        {log.body}
      </Text>
      <Attributes attributes={log.attributes} />
    </div>
  ));
}

function SpanRow(props: { span: Span; depth: number; total: number; logs: LogRecord[] }) {
  const { span, depth, total, logs } = props;
  const offset = milliseconds(span.offset);
  const length = milliseconds(span.duration);
  const left = Math.min((offset / total) * 100, 99.5);
  return (
    <details className="span">
      <summary>
        <span className="span-name" style={{ paddingLeft: Math.min(depth, 8) * 12 }}>
          {span.error && <span className="span-error">Error </span>}
          <span>{span.name}</span>
        </span>
        <span className="span-track" aria-hidden="true">
          <span
            className={span.error ? "span-bar failed" : "span-bar"}
            style={{
              left: `${left}%`,
              width: `${Math.max(Math.min((length / total) * 100, 100 - left), 0.5)}%`,
            }}
          />
        </span>
        <span className="span-time">{shortDuration(length)}</span>
      </summary>
      <div className="span-detail">
        <Text size="xs" c="dimmed">
          Starts at {shortDuration(offset)}
        </Text>
        <Attributes attributes={span.attributes} />
        {span.linkedTraceIds.map((id) => (
          <Text key={id} size="xs">
            Linked trace{" "}
            <Anchor component={Link} to={{ search: `trace=${id}` }} inherit>
              {id}
            </Anchor>
          </Text>
        ))}
        <Logs logs={logs} />
      </div>
    </details>
  );
}

export function TraceView({ id }: { id: string }) {
  const query = useQuery(TelemetryService.method.getTrace, { traceId: id });
  const [params] = useSearchParams();
  const back = new URLSearchParams(params);
  back.delete("trace");
  const trace = query.data?.trace;
  const spans = query.data?.spans ?? [];
  const logs = query.data?.logs ?? [];
  // A span can end after the first one, for example work that continues.
  const total = Math.max(
    milliseconds(trace?.duration),
    ...spans.map((s) => milliseconds(s.offset) + milliseconds(s.duration)),
    0.001,
  );
  const known = new Set(spans.map((s) => s.spanId));
  const rest = logs.filter((log) => !known.has(log.spanId));
  return (
    <>
      <Anchor component={Link} to={{ search: back.toString() }} size="sm">
        Back to the traces
      </Anchor>
      <Title order={2} my="sm" className="trace-title">
        {trace?.operation ?? "Trace"}
      </Title>
      <QueryState
        what="the trace"
        query={query}
        missing="The server does not have this trace. It keeps no routine calls, and removes old traces."
      />
      {trace && (
        <Text size="sm" c="dimmed" mb="xs">
          {trace.startTime && timestampDate(trace.startTime).toLocaleString()},{" "}
          {shortDuration(milliseconds(trace.duration))}, {spans.length}{" "}
          {spans.length === 1 ? "span" : "spans"}
        </Text>
      )}
      <div className="waterfall">
        {tree(spans).map(({ span, depth }) => (
          <SpanRow
            key={span.spanId}
            span={span}
            depth={depth}
            total={total}
            logs={logs.filter((log) => log.spanId === span.spanId)}
          />
        ))}
      </div>
      <Logs logs={rest} />
    </>
  );
}
