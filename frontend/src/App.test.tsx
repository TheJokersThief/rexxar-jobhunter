// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, expect, test } from "vitest";
import { App } from "./App";
import { JobSchema, JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { Theme } from "./testApp";

afterEach(cleanup);

const DAY = 24 * 60 * 60 * 1000;
const daysAgo = (days: number) => timestampFromDate(new Date(Date.now() - days * DAY));

function job(fields: MessageInitShape<typeof JobSchema> = {}) {
  return create(JobSchema, {
    id: 1n,
    companyName: "Acme",
    title: "Platform Engineer",
    url: "https://example.com/jobs/1",
    firstSeenTime: daysAgo(10),
    ageBasisTime: daysAgo(12),
    ...fields,
  });
}

type Page = { jobs?: ReturnType<typeof job>[]; nextPageToken?: string };

let location = "";
function Location() {
  const { pathname, search } = useLocation();
  location = pathname + search;
  return null;
}

function renderApp({
  listJobs = () => ({ jobs: [job()] }),
  getStatus = () => ({ version: "v-test", databaseReachable: true }),
  path = "/jobs",
}: {
  listJobs?: (request: { pageToken: string; newOnly: boolean }) => Page;
  getStatus?: () => { version: string; databaseReachable: boolean };
  path?: string;
} = {}) {
  const transport = createRouterTransport(({ service }) => {
    service(SystemService, { getStatus });
    service(JobService, { listJobs });
    service(RuleSetService, { listRuleSets: () => ({}) });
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
}

test("shows the fields of a Job on its card", async () => {
  renderApp({
    listJobs: () => ({
      jobs: [
        job({
          department: "Infrastructure",
          locations: ["Dublin", "Remote - EU"],
          salaryMin: 120000n,
          salaryMax: 150000n,
          salaryCurrency: "USD",
        }),
      ],
    }),
  });

  const card = await screen.findByRole("article");
  const title = screen.getByRole("link", { name: "Platform Engineer" });
  expect(title.getAttribute("href")).toBe("/jobs/1");
  const link = screen.getByRole("link", { name: "Posting for Platform Engineer" });
  expect(link.getAttribute("href")).toBe("https://example.com/jobs/1");
  expect(link.getAttribute("target")).toBe("_blank");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  for (const text of ["Acme", "Infrastructure", "Dublin; Remote - EU", "12 days ago"]) {
    expect(card.textContent).toContain(text);
  }
  expect(card.textContent).toMatch(/\$120,000.+150,000/);
  expect(screen.getByTitle("No Rule Set gives a Score yet").textContent).toBe("Score –");
});

test("shows the work mode and the Red Flags on a card", async () => {
  renderApp({
    listJobs: () => ({
      jobs: [
        job({
          workMode: "hybrid",
          redFlags: [
            { id: "family", severity: "warn", reason: "Family talk", evidence: "a family" },
          ],
        }),
      ],
    }),
  });

  const card = await screen.findByRole("article");
  expect(card.textContent).toContain("Hybrid");
  const flag = within(card).getByRole("listitem");
  expect(flag.textContent).toBe("warn: Family talk a family");
  expect(flag.className).toContain("flag-warn");
});

test("shows no work mode or Red Flag list when there is nothing to show", async () => {
  renderApp({ listJobs: () => ({ jobs: [job({ workMode: "unknown" })] }) });

  const card = await screen.findByRole("article");
  expect(card.textContent).not.toMatch(/unknown/i);
  expect(within(card).queryByRole("list")).toBeNull();
});

test("falls back for a Job without a title", async () => {
  renderApp({ listJobs: () => ({ jobs: [job({ title: "" })] }) });

  expect(await screen.findByRole("link", { name: "Untitled posting" })).toBeDefined();
});

test("shows no salary unless both bounds exist", async () => {
  renderApp({
    listJobs: () => ({ jobs: [job({ salaryMin: 120000n, salaryCurrency: "USD" })] }),
  });

  expect((await screen.findByRole("article")).textContent).not.toContain("120");
});

test("shows a salary without a currency as plain numbers", async () => {
  renderApp({ listJobs: () => ({ jobs: [job({ salaryMin: 0n, salaryMax: 90000n })] }) });

  expect((await screen.findByRole("article")).textContent).toMatch(/0.+90,000/);
});

test("shows equal salary bounds as one exact amount", async () => {
  renderApp({
    listJobs: () => ({
      jobs: [job({ salaryMin: 120000n, salaryMax: 120000n, salaryCurrency: "USD" })],
    }),
  });

  const text = (await screen.findByRole("article")).textContent;
  expect(text).toContain("$120,000");
  expect(text).not.toContain("~");
});

test("links the url as parsed, never relative to this page", async () => {
  renderApp({ listJobs: () => ({ jobs: [job({ url: "https:example.com/jobs/1" })] }) });

  const link = await screen.findByRole("link", { name: "Posting for Platform Engineer" });
  expect(link.getAttribute("href")).toBe("https://example.com/jobs/1");
});

test.each(["javascript:alert(1)", "data:text/html,x", "/relative", ""])(
  "does not link the url %j",
  async (url) => {
    renderApp({ listJobs: () => ({ jobs: [job({ url })] }) });

    const card = await screen.findByRole("article");
    expect(card.textContent).toContain("Platform Engineer");
    expect(within(card).queryByRole("link", { name: /^Posting/ })).toBeNull();
  },
);

test("marks only a Job first seen within 3 days as New", async () => {
  renderApp({
    listJobs: () => ({
      jobs: [
        job({ id: 1n, title: "Fresh", firstSeenTime: daysAgo(2.9), ageBasisTime: daysAgo(40) }),
        job({ id: 2n, title: "Stale", firstSeenTime: daysAgo(3.1), ageBasisTime: daysAgo(1) }),
      ],
    }),
  });

  const [fresh, stale] = await screen.findAllByRole("article");
  expect(fresh?.textContent).toContain("New");
  expect(stale?.textContent).not.toContain("New");
});

test("says how to add a Company when there are no Jobs", async () => {
  renderApp({ listJobs: () => ({}) });

  expect(await screen.findByText("No Jobs yet")).toBeDefined();
  const link = screen.getByRole("link", { name: "Add a Company" });
  expect(link.getAttribute("href")).toBe("/companies");
});

test("shows an error and retries", async () => {
  let calls = 0;
  renderApp({
    listJobs: ({ newOnly }) => {
      // The navigation counts the New Jobs with a request of its own.
      if (newOnly) return {};
      calls += 1;
      if (calls === 1) throw new ConnectError("down for maintenance", Code.Unavailable);
      return { jobs: [job()] };
    },
  });

  expect((await screen.findByRole("alert")).textContent).toContain("down for maintenance");
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  expect(await screen.findByRole("article")).toBeDefined();
});

const pages: Record<string, Page> = {
  "": { jobs: [job({ title: "One" })], nextPageToken: "t2" },
  t2: { jobs: [job({ title: "Two" })], nextPageToken: "t3" },
  t3: { jobs: [job({ title: "Three" })] },
};
const paged = ({ pageToken }: { pageToken: string }) => pages[pageToken] ?? {};
const follow = (name: string) => fireEvent.click(screen.getByRole("link", { name }));

test("pages forward and back, and keeps the page in the URL", async () => {
  renderApp({ listJobs: paged });

  await screen.findByRole("link", { name: "One" });
  expect(screen.queryByRole("link", { name: "Previous" })).toBeNull();
  follow("Next");
  await screen.findByRole("link", { name: "Two" });
  expect(location).toBe("/jobs?page=t2");
  follow("Next");
  await screen.findByRole("link", { name: "Three" });
  expect(location).toBe("/jobs?page=t2&page=t3");
  expect(screen.queryByRole("link", { name: "Next" })).toBeNull();
  follow("Previous");
  await screen.findByRole("link", { name: "Two" });
  follow("Previous");
  await screen.findByRole("link", { name: "One" });
  expect(location).toBe("/jobs");
});

test("opens the page that the URL names", async () => {
  renderApp({ listJobs: paged, path: "/jobs?page=t2&page=t3" });

  expect(await screen.findByRole("link", { name: "Three" })).toBeDefined();
  expect(screen.getByRole("link", { name: "Previous" })).toBeDefined();
});

test("keeps a way back from an empty later page", async () => {
  renderApp({ listJobs: () => ({}), path: "/jobs?page=gone" });

  expect(await screen.findByText("No Jobs on this page")).toBeDefined();
  expect(screen.getByRole("link", { name: "Previous" })).toBeDefined();
  expect(screen.queryByText("No Jobs yet")).toBeNull();
});

test("shows no backend status when all is well", async () => {
  let calls = 0;
  renderApp({
    getStatus: () => {
      calls += 1;
      return { version: "v-test", databaseReachable: true };
    },
  });

  await screen.findByRole("article");
  expect(calls).toBeGreaterThan(0);
  expect(screen.queryByText(/v-test|database|connected/i)).toBeNull();
});

test("shows an unreachable database", async () => {
  renderApp({ getStatus: () => ({ version: "v-test", databaseReachable: false }) });

  expect(await screen.findByText("The database is unreachable")).toBeDefined();
});

test("changes the colour mode and keeps the choice after a reload", async () => {
  localStorage.clear();
  const scheme = () => document.documentElement.getAttribute("data-mantine-color-scheme");
  renderApp();

  fireEvent.click(screen.getByRole("button", { name: "Colour mode: auto. Change to light" }));
  fireEvent.click(screen.getByRole("button", { name: "Colour mode: light. Change to dark" }));
  expect(scheme()).toBe("dark");

  cleanup();
  renderApp();
  expect(screen.getByRole("button", { name: "Colour mode: dark. Change to auto" })).toBeDefined();
  expect(scheme()).toBe("dark");
  localStorage.clear();
});

test("shows that the status call failed", async () => {
  renderApp({
    getStatus: () => {
      throw new ConnectError("no status", Code.Unavailable);
    },
  });

  expect(await screen.findByText("Not connected")).toBeDefined();
});
