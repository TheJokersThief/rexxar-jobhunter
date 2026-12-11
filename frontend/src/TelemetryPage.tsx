import "@mantine/charts/styles.css";
import "./telemetry.css";
import { useQuery } from "@connectrpc/connect-query";
import { Checkbox, Group, NativeSelect, Title } from "@mantine/core";
import { keepPreviousData } from "@tanstack/react-query";
import { useRef } from "react";
import { TelemetryService } from "./gen/rexxar/telemetry/v1/telemetry_pb";
import { HealthCharts } from "./HealthCharts";
import { useJobsUrl } from "./jobsUrl";
import { TraceList } from "./TraceList";
import { TraceView } from "./TraceView";
import { useTitle } from "./useTitle";

const RANGES = [
  { value: "1", label: "Last hour" },
  { value: "6", label: "Last 6 hours" },
  { value: "24", label: "Last 24 hours" },
  { value: "72", label: "Last 72 hours" },
];

// The server does not store these calls, so a refresh adds no telemetry.
const REFRESH_MS = 30_000;

export default function TelemetryPage() {
  useTitle("Telemetry");
  const url = useJobsUrl();
  const trace = url.params.get("trace");
  const range = url.params.get("range") ?? "1";
  const hours = RANGES.some((r) => r.value === range) ? Number(range) : 1;
  const operation = url.params.get("operation") ?? "";
  const list = useRef<HTMLElement>(null);

  const health = useQuery(
    TelemetryService.method.getHealth,
    { hours },
    { refetchInterval: REFRESH_MS, enabled: !trace, placeholderData: keepPreviousData },
  );
  const traces = useQuery(
    TelemetryService.method.listTraces,
    {
      hours,
      errorsOnly: url.shows("errors"),
      slowOnly: url.shows("slow"),
      operation,
      pageToken: url.trail.at(-1) ?? "",
    },
    { refetchInterval: REFRESH_MS, enabled: !trace, placeholderData: keepPreviousData },
  );
  if (trace) return <TraceView id={trace} />;

  const operations = traces.data?.operations ?? [];
  return (
    <>
      <Group justify="space-between" mb="sm">
        <Title order={2}>Telemetry</Title>
        <NativeSelect
          aria-label="Time range"
          data={RANGES}
          value={String(hours)}
          onChange={(e) => url.setList("range", e.currentTarget.value)}
        />
      </Group>
      <HealthCharts query={health} />
      <section ref={list} tabIndex={-1} aria-label="Traces">
        <Title order={3} mt="md" mb="xs">
          Traces
        </Title>
        <Group mb="xs">
          <Checkbox
            label="Errors only"
            checked={url.shows("errors")}
            onChange={(e) => url.setList("errors", e.currentTarget.checked ? "1" : undefined)}
          />
          <Checkbox
            label="Slow only"
            checked={url.shows("slow")}
            onChange={(e) => url.setList("slow", e.currentTarget.checked ? "1" : undefined)}
          />
          <NativeSelect
            aria-label="Operation"
            className="operation"
            data={[
              { value: "", label: "Every operation" },
              // The chosen one stays when the range no longer has it.
              ...new Set(operation ? [operation, ...operations] : operations),
            ]}
            value={operation}
            onChange={(e) => url.setList("operation", e.currentTarget.value || undefined)}
          />
        </Group>
        <TraceList query={traces} url={url} list={list} />
      </section>
    </>
  );
}
