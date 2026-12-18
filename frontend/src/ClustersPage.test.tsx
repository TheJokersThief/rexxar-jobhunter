// @vitest-environment jsdom
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { browser, renderRoute } from "./testApp";

afterEach(cleanup);

const computedTime = timestampFromDate(new Date("2026-03-01T10:00:00Z"));

const first = {
  clusters: [
    {
      terms: ["golang", "postgres"],
      size: 7,
      appliedCount: 2,
      jobs: [{ id: 3n, title: "Golang Engineer", companyName: "acme" }],
    },
  ],
  computedTime,
  totalClusterCount: 2,
  jobCount: 12,
  comparedCount: 10,
  clusteredCount: 9,
  nextPageToken: "next",
};

type Answer = Record<string, unknown>;

function renderApp(path: string, embeddingsEnabled: boolean, answer: Answer = first) {
  const calls: string[] = [];
  renderRoute(path, ({ service }) => {
    // This replaces the status of renderRoute.
    service(SystemService, { getStatus: () => ({ embeddingsEnabled }) });
    service(JobService, {
      listJobs: () => ({}),
      listClusters: (r) => {
        calls.push(r.pageToken);
        return r.pageToken ? { computedTime, clusters: [{ terms: ["figma"], size: 2 }] } : answer;
      },
    });
  });
  return calls;
}

// The status arrives after the first paint, so the checks for absence wait for
// the footer, which shows it.
const loaded = () => screen.findByText(/database is unreachable/);

test("without embeddings, there is no navigation entry and no screen", async () => {
  const calls = renderApp("/clusters", false);

  await loaded();
  await waitFor(() => expect(browser.location).toBe("/"));

  expect(screen.queryByRole("link", { name: "Clusters" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "Clusters" })).toBeNull();
  expect(calls).toEqual([]);
});

test("the screen shows each cluster with its words, size and some Jobs", async () => {
  renderApp("/clusters", true);

  await screen.findByRole("heading", { name: "golang, postgres" });
  expect(screen.getByRole("link", { name: "Clusters" })).toBeDefined();
  expect(screen.getByRole("link", { name: "Golang Engineer" }).getAttribute("href")).toBe(
    "/jobs/3",
  );
  const text = document.body.textContent;
  expect(text).toContain("7 Jobs, 2 applied");
  expect(text).toContain("and 6 more");
  expect(text).toContain("9 of 12 Jobs are in 2 clusters");
  expect(text).toContain("2 Jobs were not compared");
});

test("the screen has pages", async () => {
  const calls = renderApp("/clusters", true);

  fireEvent.click(await screen.findByRole("link", { name: "Next" }));

  await screen.findByRole("heading", { name: "figma" });
  expect(calls).toContain("next");
});

test.each([
  ["before the first computation", { pending: true }, "No clusters are computed yet"],
  ["with no cluster", { computedTime, jobCount: 1 }, "No Jobs are similar enough"],
  ["after a Rule Set change", { ...first, outdated: true }, "default Rule Set changed"],
])("the screen says so %s", async (_, answer, message) => {
  renderApp("/clusters", true, answer);

  expect(await screen.findByText(new RegExp(message))).toBeDefined();
});
