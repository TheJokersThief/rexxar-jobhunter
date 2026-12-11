// @vitest-environment jsdom
import type { ConnectRouter } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { AssessService } from "./gen/rexxar/assess/v1/assess_pb";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { browser, renderRoute, wideScreen } from "./testApp";

afterEach(() => {
  cleanup();
  window.getSelection()?.removeAllRanges();
});

const one = { id: 1n, title: "One", companyName: "Acme", url: "https://example.com/1" };

function routes({ service }: ConnectRouter) {
  service(SystemService, {
    getStatus: () => ({ embeddingsEnabled: true, assessmentEnabled: true }),
  });
  service(JobService, {
    listJobs: () => ({ jobs: [one], totalCount: 1 }),
    getJob: () => ({ job: one }),
    listClusters: () => ({ clusters: [{ terms: ["go"], size: 1, jobs: [one] }] }),
    listSimilarJobs: () => ({ jobs: [{ job: { ...one, id: 2n, title: "Other" } }] }),
  });
  service(AssessService, {
    getOverview: () => ({ failed: [{ jobId: 1n, title: "One", error: "no answer" }] }),
  });
}

const row = async (title = "One") =>
  (await screen.findByRole("link", { name: title })).closest("article, li") as HTMLElement;

for (const path of ["/", "/jobs"]) {
  test(`a click anywhere on a row of ${path} opens the Job`, async () => {
    renderRoute(path, routes);
    fireEvent.click(within(await row()).getByText("Acme"));
    await waitFor(() => expect(browser.location).toBe("/jobs/1"));
  });
}

test("a click on a row selects the Job for the reading pane", async () => {
  const undo = wideScreen();
  try {
    renderRoute("/jobs", routes);
    fireEvent.click(within(await row()).getByText("Acme"));
    await waitFor(() => expect(browser.location).toBe("/jobs?job=1"));
  } finally {
    undo();
  }
});

test("a control, a modifier click and a text selection do not open the Job", async () => {
  renderRoute("/jobs", routes);
  const card = await row();
  const company = within(card).getByText("Acme");

  fireEvent.click(within(card).getByRole("button", { name: "Shortlist One" }));
  fireEvent.click(within(card).getByRole("link", { name: "Posting for One" }));
  for (const key of ["metaKey", "ctrlKey", "shiftKey", "altKey"]) {
    fireEvent.click(company, { [key]: true });
  }
  window.getSelection()?.selectAllChildren(company);
  fireEvent.click(company);

  expect(browser.location).toBe("/jobs");
  expect(within(card).getAllByRole("link")).toHaveLength(2);
});

for (const [path, title, to] of [
  ["/clusters", "One", "/jobs/1"],
  ["/assess", "One", "/jobs/1"],
  ["/jobs/1", "Other", "/jobs/2"],
]) {
  test(`a click on a row of ${path} opens the Job`, async () => {
    renderRoute(path as string, routes);
    if (title === "Other") fireEvent.click(await screen.findByText("Similar Jobs"));
    fireEvent.click(await row(title));
    await waitFor(() => expect(browser.location).toBe(to));
  });
}
