// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { CompanyService } from "./gen/rexxar/company/v1/company_pb";
import { GetJobResponseSchema, JobService, type ListJobsRequest } from "./gen/rexxar/job/v1/job_pb";
import { CategoryDimension } from "./gen/rexxar/rules/v1/rules_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { browser, renderRoute } from "./testApp";

afterEach(cleanup);

const at = (day: number) => timestampFromDate(new Date(2026, 0, day));

// A backend that keeps one Job and applies the Overrides to it.
function renderApp({
  path = "/jobs/7",
  detail = {},
  url = "https://example.com/jobs/7",
  failure,
}: {
  path?: string;
  detail?: { redFlags?: []; snapshots?: []; description?: string };
  url?: string;
  failure?: ConnectError;
} = {}) {
  const state = { workMode: "", maturity: "", dismissed: false };
  const calls: unknown[] = [];
  const lists: ListJobsRequest[] = [];
  const write = (request: object, change: Partial<typeof state>) => {
    calls.push(request);
    if (failure) throw failure;
    Object.assign(state, change);
    return {};
  };
  const getJob = () => {
    const category = (dimension: CategoryDimension, override: string, value: string) => ({
      dimension,
      value: override || value,
      source: override ? "override" : value === "unknown" ? "" : "keyword",
    });
    return create(GetJobResponseSchema, {
      job: { id: 7n, companyId: 3n, companyName: "Acme", title: "Engineer", url },
      description: "<img src=x onerror=alert(1)>\nBuild things",
      categories: [
        category(CategoryDimension.WORK_MODE, state.workMode, "hybrid"),
        category(CategoryDimension.MATURITY, state.maturity, "unknown"),
        category(CategoryDimension.EMPLOYMENT_TYPE, "", "unknown"),
      ],
      redFlags: [
        {
          flag: { id: "family", severity: "warn", reason: "Family talk", evidence: "a family" },
          source: "rule",
          dismissed: state.dismissed,
        },
      ],
      snapshots: [{ fetchedTime: at(1) }, { fetchedTime: at(2), changedFields: ["title", "url"] }],
      ...detail,
    });
  };
  renderRoute(path, ({ service }) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      getJob,
      listJobs: (r) => {
        lists.push(r);
        return { jobs: [{ id: 7n, title: "Engineer", url }] };
      },
      setJobWorkMode: (r) => write(r, { workMode: r.workMode }),
      dismissRedFlag: (r) => write(r, { dismissed: true }),
      undismissRedFlag: (r) => write(r, { dismissed: false }),
    });
    service(CompanyService, {
      setCompanyMaturity: (r) => write(r, { maturity: r.maturity }),
    });
  });
  return Object.assign(calls, { lists });
}

const select = (name: string) => screen.getByLabelText<HTMLSelectElement>(name);
const choose = (name: string, value: string) =>
  fireEvent.change(select(name), { target: { value } });
const row = (name: string) => screen.getByRole("row", { name: new RegExp(`^${name}`) });
const maturity = "Override maturity of Acme (all its Jobs)";

test("shows the Job, its Categories, flags, history and description as text", async () => {
  renderApp();

  expect(await screen.findByRole("heading", { name: "Engineer" })).toBeDefined();
  expect(row("Work mode").textContent).toContain("hybridkeyword");
  expect(row("Employment type").textContent).toContain("unknownnone");
  const text = document.body.textContent;
  expect(text).toContain("warn: Family talk a family (source: rule)");
  expect(text).toContain("Changed: title, url");
  expect(text).toContain("First Snapshot");
  expect(text).toContain("<img src=x onerror=alert(1)>");
  expect(document.querySelector("img")).toBeNull();
  const link = screen.getByRole("link", { name: "Posting for Engineer" });
  expect(link.getAttribute("href")).toBe("https://example.com/jobs/7");
  expect(link.getAttribute("rel")).toBe("noopener noreferrer");
});

test("does not link an address that is not http", async () => {
  renderApp({ url: "javascript:alert(1)" });

  await screen.findByRole("heading", { name: "Engineer" });
  expect(screen.queryByRole("link", { name: "Posting for Engineer" })).toBeNull();
});

test("leaves out empty flags, and says when there are no Snapshots or description", async () => {
  renderApp({ detail: { redFlags: [], snapshots: [], description: "" } });

  expect(await screen.findByText("No Snapshots")).toBeDefined();
  expect(screen.queryByRole("region", { name: "Red Flags" })).toBeNull();
  expect(screen.getByText("No description")).toBeDefined();
});

test.each([
  ["Override work mode", "remote", { id: 7n, workMode: "remote" }],
  [maturity, "startup", { id: 3n, maturity: "startup" }],
])("sets and clears: %s", async (label, value, request) => {
  const calls = renderApp();
  await screen.findByRole("heading", { name: "Engineer" });

  choose(label, value);
  await waitFor(() => expect(select(label).value).toBe(value));
  expect(calls[0]).toMatchObject(request);
  await waitFor(() => expect(select(label).disabled).toBe(false));
  choose(label, "");
  await waitFor(() => expect(select(label).value).toBe(""));
  expect(calls).toHaveLength(2);
});

test("dismisses a Red Flag and brings it back", async () => {
  const calls = renderApp();

  fireEvent.click(await screen.findByRole("button", { name: "Dismiss Red Flag: Family talk" }));
  fireEvent.click(await screen.findByRole("button", { name: "Undismiss Red Flag: Family talk" }));

  expect(
    await screen.findByRole("button", { name: "Dismiss Red Flag: Family talk" }),
  ).toBeDefined();
  expect(calls[0]).toMatchObject({ jobId: 7n, flagId: "family" });
});

test.each([
  ["a work mode Override", () => choose("Override work mode", "remote")],
  ["a maturity Override", () => choose(maturity, "startup")],
  ["a dismissal", () => fireEvent.click(screen.getByRole("button", { name: /^Dismiss/ }))],
])("says why %s fails", async (_, change) => {
  renderApp({ failure: new ConnectError("database is busy", Code.Internal) });
  await screen.findByRole("heading", { name: "Engineer" });

  change();

  expect((await screen.findByRole("alert")).textContent).toContain("database is busy");
});

test("shows why the Job does not load", async () => {
  renderRoute("/jobs/9", ({ service }) => {
    service(JobService, {
      getJob: () => {
        throw new ConnectError("no Job has this id", Code.NotFound);
      },
    });
  });

  expect((await screen.findByRole("alert")).textContent).toBe("This job no longer exists.");
  // A Job that is gone stays gone.
  expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
});

test("offers to load a Job again after another failure", async () => {
  renderRoute("/jobs/9", ({ service }) => {
    service(JobService, {
      getJob: () => {
        throw new ConnectError("database is busy", Code.Internal);
      },
    });
  });

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Cannot load the Job: database is busy",
  );
  expect(screen.getByRole("button", { name: "Retry" })).toBeDefined();
});

test("does not ask for a Job id that is not a number", async () => {
  renderApp({ path: "/jobs/abc" });

  expect(await screen.findByText("No such Job")).toBeDefined();
});

test("opens a Job from its card and returns to the same list", async () => {
  renderApp({ path: "/jobs?closed=1&sort=age" });

  fireEvent.click(await screen.findByRole("link", { name: "Engineer" }));
  await screen.findByRole("heading", { name: "Engineer", level: 2 });
  expect(browser.location).toBe("/jobs/7?closed=1&sort=age");
  expect(screen.getByRole("link", { name: "Back to Jobs" }).getAttribute("href")).toBe(
    "/jobs?closed=1&sort=age",
  );
  act(() => browser.back());

  await screen.findByLabelText("Sort");
  expect(browser.location).toBe("/jobs?closed=1&sort=age");
});

test("keeps unsaved Rules while another screen shows", async () => {
  const { lists } = renderApp({ path: "/jobs?rules=new" });
  const edit = () => screen.getByRole("button", { name: "Edit rules" }) as HTMLButtonElement;
  await waitFor(() => expect(edit().disabled).toBe(false));
  fireEvent.click(edit());
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Draft" } });
  fireEvent.click(screen.getByRole("button", { name: "Add Rule" }));
  fireEvent.change(screen.getByLabelText(/Title words/), { target: { value: "senior" } });
  const previewed = () => {
    const choice = lists.at(-1)?.ruleSet;
    return choice?.case === "definition" ? choice.value.rules.length : 0;
  };
  await waitFor(() => expect(previewed()).toBe(1));

  fireEvent.click(await screen.findByRole("link", { name: "Engineer" }));
  await screen.findByRole("link", { name: "Back to Jobs" });
  const sent = lists.length;
  act(() => browser.back());
  await waitFor(() => expect(edit().disabled).toBe(false));
  await waitFor(() => expect(lists.length).toBeGreaterThan(sent));
  // The return asks with the draft at once, not with the saved Rules first.
  expect(lists[sent]?.ruleSet).toMatchObject({ case: "definition", value: { rules: [{}] } });
  fireEvent.click(edit());

  expect(screen.getByLabelText<HTMLInputElement>("Name").value).toBe("Draft");
});
