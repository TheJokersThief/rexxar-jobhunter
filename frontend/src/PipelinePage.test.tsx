// @vitest-environment jsdom
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { PipelineService } from "./gen/rexxar/pipeline/v1/pipeline_pb";
import { renderRoute } from "./testApp";

afterEach(cleanup);

const item = (id: bigint) => ({ id, kind: "poll", attempts: 5, lastError: `<i>timeout ${id}</i>` });

function renderApp({ failure, empty }: { failure?: ConnectError; empty?: boolean } = {}) {
  let dead = empty ? [] : [item(1n), item(2n)];
  const calls: unknown[] = [];
  const write = (request: object) => {
    calls.push(request);
    if (failure) throw failure;
  };
  const die = (id: bigint) => dead.push(item(id));
  renderRoute("/pipeline", ({ service }) => {
    service(CompanyService, { listCompanies: () => ({ companies: [{ id: 3n, name: "Acme" }] }) });
    service(PipelineService, {
      getPipelineStatus: () => ({ queueDepth: 4n, deadItemCount: BigInt(dead.length) }),
      // One item for each page.
      listDeadWorkItems: ({ pageToken }) => {
        const at = Number(pageToken || 0);
        return {
          workItems: dead.slice(at, at + 1),
          nextPageToken: at + 1 < dead.length ? String(at + 1) : "",
        };
      },
      retryWorkItem: (r) => {
        write(r);
        dead = dead.filter((w) => w.id !== r.id);
        return {};
      },
      rerunNormalizer: (r) => {
        write(r);
        return { queued: 9 };
      },
    });
  });
  return Object.assign(calls, { die });
}

const button = (name: string) => screen.findByRole("button", { name });
const rerun = async () => fireEvent.click(await button("Re-run Normalizer"));

test("shows the queue, the last Poll and each page of dead items as text", async () => {
  renderApp();

  expect(await screen.findByText("Queue depth: 4")).toBeDefined();
  expect(screen.getByText("Last Poll: Never")).toBeDefined();
  expect(await screen.findByText("<i>timeout 1</i>")).toBeDefined();
  fireEvent.click(await button("Show more"));
  expect(await screen.findByText("<i>timeout 2</i>")).toBeDefined();
});

test("says when there are no dead items", async () => {
  renderApp({ empty: true });

  expect(await screen.findByText("No dead Work Items")).toBeDefined();
});

test("shows an item that dies while the page is open", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const { die } = renderApp({ empty: true });
  await screen.findByText("No dead Work Items");

  die(7n);
  await act(() => vi.advanceTimersByTimeAsync(5000));

  expect(await screen.findByText("<i>timeout 7</i>")).toBeDefined();
  vi.useRealTimers();
});

test("retries a dead item", async () => {
  const calls = renderApp();

  fireEvent.click(await button("Retry poll Work Item 1"));

  expect(await button("Retry poll Work Item 2")).toBeDefined();
  await waitFor(() => expect(screen.queryByText("<i>timeout 1</i>")).toBeNull());
  expect(calls[0]).toMatchObject({ id: 1n });
});

test.each([
  ["0", "all Companies"],
  ["3", "one Company"],
])("re-runs the Normalizer for Company %s (%s)", async (company) => {
  const calls = renderApp();
  await screen.findByRole("option", { name: "Acme" });
  fireEvent.change(screen.getByLabelText("Company"), { target: { value: company } });

  await rerun();

  expect((await screen.findByRole("status")).textContent).toBe("Queued 9 Jobs");
  expect(calls[0]).toMatchObject({ companyId: BigInt(company) });
});

test.each([
  ["a retry", async () => fireEvent.click(await button("Retry poll Work Item 1"))],
  ["a re-run", rerun],
])("says why %s fails", async (_, change) => {
  renderApp({ failure: new ConnectError("database is busy", Code.Internal) });

  await change();

  expect((await screen.findByRole("alert")).textContent).toContain("database is busy");
});

test("shows why the status and the dead items do not load", async () => {
  const fail = () => {
    throw new ConnectError("down", Code.Unavailable);
  };
  renderRoute("/pipeline", ({ service }) => {
    service(PipelineService, { getPipelineStatus: fail, listDeadWorkItems: fail });
    service(CompanyService, { listCompanies: () => ({}) });
  });

  await waitFor(() => expect(screen.getAllByRole("alert")).toHaveLength(2));
});
