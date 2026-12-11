import { timestampDate } from "@bufbuild/protobuf/wkt";
import { BarChart, LineChart } from "@mantine/charts";
import { Card, Text } from "@mantine/core";
import type { GetHealthResponse } from "./gen/rexxar/telemetry/v1/telemetry_pb";
import { QueryState } from "./QueryState";

const CHARTS = [
  { id: "requests", title: "Requests", bars: true },
  { id: "latency", title: "Request latency", unit: " ms" },
  { id: "queueDepth", title: "Queue depth" },
  { id: "queueAge", title: "Age of the oldest queued item", unit: " s" },
  { id: "polls", title: "Polls by job board system", bars: true },
  { id: "llmTime", title: "LLM and embeddings time per call", unit: " ms", scale: 1000 },
  { id: "tokens", title: "LLM tokens", bars: true },
  { id: "memory", title: "Go memory", unit: " MiB" },
  { id: "goroutines", title: "Goroutines" },
];

// Colours that both looks and both colour schemes set.
const COLORS = [
  "var(--mantine-color-amber-8)",
  "var(--mantine-color-dimmed)",
  "var(--mantine-color-teal-6)",
  "var(--mantine-color-blue-6)",
  "var(--mantine-color-grape-5)",
];

const color = (name: string, i: number) => {
  if (name === "Errors") return "var(--mantine-color-red-text)";
  if (name === "Succeeded") return COLORS[0] as string;
  return COLORS[i % COLORS.length] as string;
};

type Spec = (typeof CHARTS)[number];

function Chart({ spec, data }: { spec: Spec; data: GetHealthResponse }) {
  const series = data.series.filter((s) => s.chart === spec.id);
  const long = data.times.length > 1 && span(data) > 24 * 3600 * 1000;
  const rows = data.times.map((time) => {
    const at = timestampDate(time);
    const row: Record<string, string | number | null> = {
      time: at.toLocaleString([], {
        ...(long && { month: "short", day: "numeric" }),
        hour: "2-digit",
        minute: "2-digit",
      }),
    };
    for (const s of series) {
      const point = s.points.find(
        (p) => p.time?.seconds === time.seconds && p.time.nanos === time.nanos,
      );
      row[s.name] = point ? Math.round(point.value * (spec.scale ?? 1) * 100) / 100 : null;
    }
    return row;
  });
  const props = {
    h: 180,
    data: rows,
    dataKey: "time",
    series: series.map((s, i) => ({ name: s.name, color: color(s.name, i) })),
    withLegend: series.length > 1,
    unit: spec.unit,
    // Room for a label such as "1200 ms".
    yAxisProps: { width: 68 },
  };
  return (
    <Card component="figure" withBorder padding="xs" className="chart" aria-label={spec.title}>
      <Text component="figcaption" size="sm" mb={4}>
        {spec.title}
      </Text>
      {series.length === 0 ? (
        <Text size="xs" c="dimmed">
          No data in this range
        </Text>
      ) : spec.bars ? (
        // Stacked, because bars side by side are too thin to see.
        <BarChart {...props} type="stacked" />
      ) : (
        <LineChart {...props} curveType="linear" connectNulls dotProps={{ r: 2, strokeWidth: 0 }} />
      )}
    </Card>
  );
}

function span(data: GetHealthResponse) {
  const first = data.times[0];
  const last = data.times.at(-1);
  return first && last ? timestampDate(last).getTime() - timestampDate(first).getTime() : 0;
}

export function HealthCharts({
  query,
}: {
  query: { data: GetHealthResponse | undefined; error: Error | null; refetch: () => unknown };
}) {
  return (
    <>
      <QueryState what="the health data" query={query} />
      {query.data && (
        <div className="charts">
          {CHARTS.map((spec) => (
            <Chart key={spec.id} spec={spec} data={query.data as GetHealthResponse} />
          ))}
        </div>
      )}
    </>
  );
}
