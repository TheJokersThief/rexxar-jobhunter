// @vitest-environment jsdom
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { JobService, JobSort, type ListJobsRequest } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { Theme } from "./testApp";

afterEach(cleanup);

let location = "";
function Location() {
  location = useLocation().search;
  return null;
}

function renderApp(path = "/jobs", failure?: ConnectError) {
  const requests: ListJobsRequest[] = [];
  let ignored = false;
  const transport = createRouterTransport(({ service }) => {
    service(SystemService, { getStatus: () => ({}) });
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: (request) => {
        // The navigation counts the New Jobs with a request of its own.
        if (request.newOnly) return {};
        requests.push(request);
        return {
          totalCount: 1,
          jobs: [{ id: 7n, title: "Engineer", ignored, closed: true, companyDisabled: true }],
        };
      },
      setJobIgnored: (request) => {
        if (failure) throw failure;
        ignored = request.ignored;
        return {};
      },
    });
  });
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <TransportProvider transport={transport}>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[path]}>
          <App />
          <Location />
        </MemoryRouter>
      </QueryClientProvider>
    </TransportProvider>,
    { wrapper: Theme },
  );
  return requests;
}

test.each([
  ["closed", "closed", "showClosed"],
  ["not for me", "ignored", "showIgnored"],
  ["disabled Companies", "disabled", "showDisabledCompanies"],
] as const)("shows %s Jobs, keeps that in the URL and resets paging", async (label, key, field) => {
  const requests = renderApp("/jobs?page=t2");
  await screen.findByRole("article");

  fireEvent.click(screen.getByLabelText(label));

  expect(location).toBe(`?${key}=1`);
  await waitFor(() => expect(requests.at(-1)).toMatchObject({ [field]: true, pageToken: "" }));
  fireEvent.click(screen.getByLabelText(label));
  expect(location).toBe("");
});

test("sorts, keeps the sort in the URL and resets paging", async () => {
  const requests = renderApp("/jobs?page=t2");
  await screen.findByRole("article");

  fireEvent.change(screen.getByLabelText("Sort"), { target: { value: "title" } });

  expect(location).toBe("?sort=title");
  await waitFor(() =>
    expect(requests.at(-1)).toMatchObject({ sort: JobSort.TITLE, pageToken: "" }),
  );
});

test("reads the toggles and the sort from the URL", async () => {
  const requests = renderApp("/jobs?closed=1&sort=age");
  await screen.findByRole("article");

  expect(screen.getByLabelText<HTMLInputElement>("closed").checked).toBe(true);
  expect(screen.getByLabelText<HTMLSelectElement>("Sort").value).toBe("age");
  expect(requests[0]).toMatchObject({ showClosed: true, sort: JobSort.AGE });
});

test("ignores a Job and shows it again", async () => {
  renderApp("/jobs?ignored=1");
  const card = await screen.findByRole("article");
  expect(card.textContent).toContain("Closed");
  expect(card.textContent).toContain("Company disabled");

  fireEvent.click(screen.getByRole("button", { name: "Not for me: Engineer" }));
  fireEvent.click(await screen.findByRole("button", { name: "Bring back: Engineer" }));

  expect(await screen.findByRole("button", { name: "Not for me: Engineer" })).toBeDefined();
});

test("says why a Job cannot be ignored", async () => {
  renderApp("/jobs", new ConnectError("no Job has this id", Code.NotFound));

  fireEvent.click(await screen.findByRole("button", { name: "Not for me: Engineer" }));

  expect((await screen.findByRole("alert")).textContent).toContain("no Job has this id");
});
