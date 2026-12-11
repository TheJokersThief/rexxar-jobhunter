// @vitest-environment jsdom
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { TelemetryService } from "./gen/rexxar/telemetry/v1/telemetry_pb";
import { browser, renderRoute } from "./testApp";

afterEach(cleanup);

const trace = {
  traceId: "t1",
  operation: "rexxar.job.v1.JobService/ListJobs",
  startTime: { seconds: 1_700_000_000n },
  duration: { seconds: 1n, nanos: 500_000_000 },
  error: true,
  slow: true,
};

function renderApp(path: string, enabled = true) {
  const requests: { errorsOnly: boolean; slowOnly: boolean; operation: string; hours: number }[] =
    [];
  renderRoute(path, ({ service }) => {
    service(SystemService, { getStatus: () => ({ telemetryEnabled: enabled }) });
    service(TelemetryService, {
      getHealth: () => ({
        times: [{ seconds: 1_700_000_000n }],
        series: [{ chart: "requests", name: "Requests", points: [] }],
      }),
      listTraces: (request) => {
        requests.push(request);
        return { traces: [trace], operations: [trace.operation] };
      },
      getTrace: () => ({
        trace,
        spans: [
          { spanId: "a", name: "POST /rexxar.*", duration: { seconds: 1n } },
          {
            spanId: "b",
            parentSpanId: "a",
            name: "sqlite ListJobs",
            offset: { nanos: 500_000_000 },
            duration: { nanos: 250_000_000 },
            error: true,
            attributes: [{ key: "db.system.name", value: "sqlite" }],
            linkedTraceIds: ["t0"],
          },
        ],
        logs: [{ spanId: "b", severity: "ERROR", body: "list jobs" }],
      }),
    });
  });
  return requests;
}

test("has no view and no link when telemetry is off", async () => {
  renderApp("/telemetry", false);

  await waitFor(() => expect(browser.location).toBe("/"));
  expect(screen.queryByRole("link", { name: "Telemetry" })).toBeNull();
});

test("shows the charts and the traces, and filters them", async () => {
  const requests = renderApp("/telemetry");

  expect(await screen.findByRole("link", { name: "Telemetry" })).toBeDefined();
  expect(await screen.findByRole("figure", { name: "Requests" })).toBeDefined();
  expect(screen.getByRole("figure", { name: "Queue depth" }).textContent).toContain("No data");
  expect(await screen.findByRole("link", { name: trace.operation })).toBeDefined();
  expect(screen.getByText("1.50 s")).toBeDefined();

  fireEvent.click(screen.getByRole("checkbox", { name: "Errors only" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Slow only" }));
  await screen.findByRole("option", { name: trace.operation });
  fireEvent.change(screen.getByRole("combobox", { name: "Operation" }), {
    target: { value: trace.operation },
  });
  fireEvent.change(screen.getByRole("combobox", { name: "Time range" }), {
    target: { value: "72" },
  });

  await waitFor(() =>
    expect(requests.at(-1)).toMatchObject({
      hours: 72,
      errorsOnly: true,
      slowOnly: true,
      operation: trace.operation,
    }),
  );
});

test("shows a trace as a waterfall with attributes and logs", async () => {
  renderApp("/telemetry?trace=t1");

  const span = await screen.findByText("sqlite ListJobs");
  fireEvent.click(span);
  expect(screen.getByText("db.system.name")).toBeDefined();
  expect(screen.getByText("list jobs")).toBeDefined();
  expect(screen.getByRole("link", { name: "t0" }).getAttribute("href")).toBe("/telemetry?trace=t0");
  expect(screen.getByRole("link", { name: "Back to the traces" })).toBeDefined();
});
