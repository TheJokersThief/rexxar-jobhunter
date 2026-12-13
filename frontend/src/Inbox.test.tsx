// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import type { ConnectRouter } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { JobSchema, JobService, JobSort, type ListJobsRequest } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { browser, renderRoute } from "./testApp";

afterEach(cleanup);

const job = (id: bigint, title: string, fields: MessageInitShape<typeof JobSchema> = {}) =>
  create(JobSchema, { id, title, companyName: "Acme", ...fields });

const at = (day: number) => timestampFromDate(new Date(Date.UTC(2026, 0, day)));

// Two New Jobs, until the Rule Set is marked as seen after them.
function backend({ saved = true, starred = [] as ReturnType<typeof job>[] } = {}) {
  const requests: ListJobsRequest[] = [];
  const marks: (string | undefined)[] = [];
  let seen = at(1);
  const fresh = () => (timestampDate(seen) < timestampDate(at(10)) ? 2 : 0);
  const routes = ({ service }: ConnectRouter) => {
    service(RuleSetService, {
      listRuleSets: () => ({
        ruleSets: saved ? [{ id: 4n, name: "mine", isDefault: true, ruleSet: {} }] : [],
      }),
      markRuleSetSeen: (r) => {
        marks.push(r.time && timestampDate(r.time).toISOString().slice(0, 10));
        const previousViewedTime = seen;
        seen = r.time ?? at(20);
        return { previousViewedTime };
      },
    });
    service(JobService, {
      listJobs: (r) => {
        requests.push(r);
        const jobs = r.starredOnly
          ? starred
          : fresh() || !r.newOnly
            ? [job(1n, "One", { isNew: true }), job(2n, "Two", { isNew: true })]
            : [];
        return {
          jobs,
          totalCount: jobs.length,
          newCount: fresh(),
          ruleSetId: saved ? 4n : 0n,
          listedTime: at(10),
        };
      },
      getJob: ({ id }) => ({ job: job(id, "One") }),
    });
  };
  return { routes, requests, marks };
}

const inbox = () => screen.getByRole("link", { name: /^Inbox/ });
const listed = (requests: ListJobsRequest[]) => requests.filter((r) => r.pageSize !== 1);

test("opens on the New Jobs and counts them in the navigation", async () => {
  const { routes, requests } = backend();
  renderRoute("/", routes);

  await screen.findByRole("link", { name: "One" });
  await waitFor(() => expect(inbox().textContent).toBe("Inbox2 new"));
  expect(listed(requests)[0]).toMatchObject({
    newOnly: true,
    starredOnly: false,
    showClosed: false,
    showIgnored: false,
    sort: JobSort.SCORE,
    ruleSet: { case: "ruleSetId", value: 4n },
  });
  expect(document.title).toBe("Inbox · Rexxar Jobhunter");
});

test("counts zero in the navigation when the Inbox is empty", async () => {
  renderRoute("/", ({ service }) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, { listJobs: () => ({}) });
  });

  await waitFor(() => expect(inbox().textContent).toBe("Inbox0 new"));
});

test("marks the Jobs as seen, says that all is done, and can undo", async () => {
  const { routes, marks } = backend();
  renderRoute("/", routes);

  fireEvent.click(await screen.findByRole("button", { name: "I'm done for now" }));

  await screen.findByRole("heading", { name: "You're up to date" });
  const main = within(screen.getByRole("main"));
  expect(main.getByRole("link", { name: "Shortlist" }).getAttribute("href")).toBe("/shortlist");
  expect(main.getByRole("link", { name: "All Jobs" }).getAttribute("href")).toBe("/jobs");
  expect(inbox().textContent).toBe("Inbox0 new");
  // The time of the list, so that a Job that came later stays New.
  expect(marks).toEqual(["2026-01-10"]);

  fireEvent.click(screen.getByRole("button", { name: "Undo" }));

  await screen.findByRole("link", { name: "One" });
  expect(marks).toEqual(["2026-01-10", "2026-01-01"]);
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

test("without a Rule Set, there is nothing to mark as seen", async () => {
  renderRoute("/", backend({ saved: false }).routes);

  await screen.findByRole("link", { name: "One" });
  expect(screen.queryByRole("button", { name: "I'm done for now" })).toBeNull();
  expect(screen.getByRole("main").textContent).toContain("for 3 days");
});

test.each(["?sort=age", "?closed=1", "?ignored=1", "?disabled=1", "?rules=new"])(
  "sends an old list link %s to All Jobs",
  async (search) => {
    renderRoute(`/${search}`, backend().routes);

    await waitFor(() => expect(browser.location).toBe(`/jobs${search}`));
  },
);

test("goes back from a Job to the list that it came from", async () => {
  renderRoute("/", backend().routes);

  fireEvent.click(await screen.findByRole("link", { name: "One" }));
  const back = await screen.findByRole("link", { name: "Back to Inbox" });
  expect(back.getAttribute("href")).toBe("/");
});

test("shows the Shortlist, newest star first, with Closed Jobs marked", async () => {
  const { routes, requests } = backend({
    starred: [job(5n, "Gone", { starred: true, closed: true })],
  });
  renderRoute("/shortlist", routes);

  const card = await screen.findByRole("article");
  expect(within(card).getByText("Closed")).toBeDefined();
  expect(
    within(card).getByRole("button", { name: "Shortlist Gone" }).getAttribute("aria-pressed"),
  ).toBe("true");
  expect(listed(requests)[0]).toMatchObject({ starredOnly: true, sort: JobSort.STARRED });

  fireEvent.change(screen.getByRole("combobox", { name: "Sort" }), { target: { value: "score" } });

  await waitFor(() => expect(listed(requests).at(-1)?.sort).toBe(JobSort.SCORE));
  expect(browser.location).toBe("/shortlist?sort=score");
});

test("offers to undo a removal from the Shortlist", async () => {
  const starred = [job(5n, "Gone", { starred: true })];
  const { routes } = backend({ starred });
  const calls: boolean[] = [];
  renderRoute("/shortlist", (router) => {
    routes(router);
    router.service(JobService, {
      setJobStarred: (r) => {
        calls.push(r.starred);
        if (r.starred) starred.push(job(r.id, "Gone", { starred: true }));
        else starred.length = 0;
        return {};
      },
      listJobs: () => ({ jobs: [...starred], totalCount: starred.length }),
    });
  });

  fireEvent.click(await screen.findByRole("button", { name: "Shortlist Gone" }));
  await screen.findByText('Removed "Gone" from your Shortlist.');
  await screen.findByText("Your Shortlist is empty");
  fireEvent.click(screen.getByRole("button", { name: "Undo" }));

  await screen.findByRole("link", { name: "Gone" });
  expect(calls).toEqual([false, true]);
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

test("goes back to the first page after marking as seen", async () => {
  renderRoute("/?page=abc", backend().routes);

  fireEvent.click(await screen.findByRole("button", { name: "I'm done for now" }));

  await screen.findByRole("heading", { name: "You're up to date" });
  expect(browser.location).toBe("/");
});

test("says when the Shortlist is empty", async () => {
  renderRoute("/shortlist", backend().routes);

  expect(await screen.findByText("Your Shortlist is empty")).toBeDefined();
});
