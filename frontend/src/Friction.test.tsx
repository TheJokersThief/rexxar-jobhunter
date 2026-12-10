// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, type ConnectRouter } from "@connectrpc/connect";
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { JobSchema, JobService } from "./gen/rexxar/job/v1/job_pb";
import { PipelineService } from "./gen/rexxar/pipeline/v1/pipeline_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { browser, renderRoute } from "./testApp";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const job = (id: bigint, title: string, fields: MessageInitShape<typeof JobSchema> = {}) =>
  create(JobSchema, { id, title, companyName: "Acme", ...fields });

// A list of three Jobs that obeys Ignore.
function backend(fail?: () => boolean, showIgnored = false, hold?: Promise<void>) {
  const ignored = new Set<bigint>();
  const calls: [bigint, boolean][] = [];
  return {
    calls,
    routes: ({ service }: ConnectRouter) => {
      service(RuleSetService, { listRuleSets: () => ({}) });
      service(JobService, {
        listJobs: () => ({
          jobs: [job(1n, "One"), job(2n, "Two"), job(3n, "Three")]
            .filter((j) => showIgnored || !ignored.has(j.id))
            .map((j) => ({ ...j, ignored: ignored.has(j.id) })),
        }),
        getJob: ({ id }) => ({ job: job(id, "One") }),
        setJobIgnored: async (r) => {
          await hold;
          if (fail?.()) throw new ConnectError("database is busy", Code.Internal);
          calls.push([r.id, r.ignored]);
          if (r.ignored) ignored.add(r.id);
          else ignored.delete(r.id);
          return {};
        },
      });
    },
  };
}

const link = (name: string) => screen.getByRole("link", { name });
const focused = (name: string) => waitFor(() => expect(document.activeElement).toBe(link(name)));

async function ignore(name: string) {
  const button = await screen.findByRole("button", { name: `Not for me: ${name}` });
  button.focus();
  fireEvent.click(button);
}

test("offers to undo an Ignore, in a live region", async () => {
  const { routes, calls } = backend();
  renderRoute("/jobs", routes);
  await screen.findByRole("link", { name: "Two" });
  const live = document.querySelector(".toast") as HTMLElement;
  expect(live.getAttribute("aria-live")).toBe("polite");
  expect(live.textContent).toBe("");

  await ignore("Two");
  await waitFor(() => expect(live.textContent).toContain('Marked "Two" not for me.'));
  const undo = within(live).getByRole("button", { name: "Undo" });
  await waitFor(() => expect(undo.hasAttribute("disabled")).toBe(false));
  undo.focus();
  fireEvent.click(undo);

  await focused("Two");
  expect(calls).toEqual([
    [2n, true],
    [2n, false],
  ]);
  expect(live.textContent).toBe("");
});

test.each([
  ["One", "Two"],
  ["Two", "Three"],
  ["Three", "Two"],
])("moves the focus from the ignored %s to %s", async (gone, next) => {
  renderRoute("/jobs", backend().routes);

  await ignore(gone);

  await focused(next);
  expect(screen.queryByRole("link", { name: gone })).toBeNull();
});

test("moves the focus to the list when no row is left", async () => {
  renderRoute("/jobs", backend().routes);

  await ignore("One");
  await focused("Two");
  await ignore("Two");
  await focused("Three");
  await ignore("Three");

  const list = screen.getByRole("region", { name: "Job list" });
  await waitFor(() => expect(document.activeElement).toBe(list));
});

test("keeps the focus on an ignored row that stays", async () => {
  renderRoute("/jobs?ignored=1", backend(undefined, true).routes);

  await ignore("Two");

  await screen.findByRole("button", { name: "Bring back: Two" });
  await focused("Two");
});

test("shows the error of an Ignore beside its row only", async () => {
  renderRoute("/jobs", backend(() => true).routes);

  await ignore("Two");

  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe("database is busy");
  expect(alert.closest("article")?.textContent).toContain("Two");
  expect(screen.getAllByRole("alert")).toHaveLength(1);
});

test("keeps the Undo when another Job is un-ignored", async () => {
  renderRoute("/jobs?ignored=1", backend(undefined, true).routes);
  await ignore("One");
  await screen.findByRole("button", { name: "Bring back: One" });
  const two = screen.getByRole("button", { name: "Not for me: Two" });
  await waitFor(() => expect(two.hasAttribute("disabled")).toBe(false));
  await ignore("Two");
  const one = screen.getByRole("button", { name: "Bring back: One" });
  await waitFor(() => expect(one.hasAttribute("disabled")).toBe(false));

  fireEvent.click(one);

  await screen.findByRole("button", { name: "Not for me: One" });
  expect(document.querySelector(".toast")?.textContent).toContain('Marked "Two" not for me.');
});

test("leaves the focus on another row that the user moved to", async () => {
  let release = () => {};
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  renderRoute("/jobs", backend(undefined, false, hold).routes);
  await ignore("Two");
  link("Three").focus();

  release();

  await waitFor(() => expect(screen.queryByRole("link", { name: "Two" })).toBeNull());
  // The focus moves in a timeout after the new list.
  await act(() => new Promise((resolve) => setTimeout(resolve, 20)));
  expect(document.activeElement).toBe(link("Three"));
});

const pages = ({ service }: ConnectRouter) => {
  service(RuleSetService, { listRuleSets: () => ({}) });
  service(JobService, {
    listJobs: ({ pageToken }) =>
      pageToken ? { jobs: [job(2n, "Two")] } : { jobs: [job(1n, "One")], nextPageToken: "t2" },
  });
};

test("starts another page at the top of the list, with the focus there", async () => {
  const scroll = vi.spyOn(HTMLElement.prototype, "scrollIntoView");
  renderRoute("/jobs", pages);
  await screen.findByRole("link", { name: "One" });
  const list = screen.getByRole("region", { name: "Job list" });

  for (const [name, title] of [
    ["Next", "Two"],
    ["Previous", "One"],
  ] as const) {
    scroll.mockClear();
    const turn = link(name);
    turn.focus();
    fireEvent.click(turn);
    await screen.findByRole("link", { name: title });
    expect(scroll.mock.contexts).toEqual([list]);
    expect(document.activeElement).toBe(list);
  }
});

test.each([
  ["Back to Jobs", () => fireEvent.click(link("Back to Jobs"))],
  ["the back button", () => act(() => browser.back())],
])("returns with %s to the same place in the list", async (_, goBack) => {
  const scroll = vi.spyOn(window, "scrollTo");
  vi.spyOn(window, "scrollY", "get").mockReturnValue(1800);
  renderRoute("/jobs?sort=age", backend().routes);

  fireEvent.click(await screen.findByRole("link", { name: "Two" }));
  await screen.findByRole("link", { name: "Back to Jobs" });
  // The Job starts at its top.
  expect(scroll).toHaveBeenLastCalledWith(0, 0);
  goBack();

  await focused("Two");
  expect(scroll).toHaveBeenLastCalledWith(0, 1800);
});

test("does not scroll a list that is opened from the header", async () => {
  const scroll = vi.spyOn(window, "scrollTo");
  vi.spyOn(window, "scrollY", "get").mockReturnValue(1800);
  renderRoute("/jobs", backend().routes);

  fireEvent.click(await screen.findByRole("link", { name: "Two" }));
  await screen.findByRole("link", { name: "Back to Jobs" });
  fireEvent.click(link("All Jobs"));
  await screen.findByRole("link", { name: "Two" });

  expect(scroll).not.toHaveBeenCalledWith(0, 1800);
});

test.each(["metaKey", "ctrlKey", "shiftKey"])(
  "keeps no place for a Job opened in another tab (%s)",
  async (key) => {
    const scroll = vi.spyOn(window, "scrollTo");
    vi.spyOn(window, "scrollY", "get").mockReturnValue(1800);
    renderRoute("/jobs", backend().routes);
    fireEvent.click(await screen.findByRole("link", { name: "Two" }), { [key]: true });
    fireEvent.click(link("Companies"));
    act(() => browser.back());
    await screen.findByRole("link", { name: "Two" });

    expect(scroll).not.toHaveBeenCalledWith(0, 1800);
  },
);

test("drops the kept place when the list is opened anew", async () => {
  const scroll = vi.spyOn(window, "scrollTo");
  vi.spyOn(window, "scrollY", "get").mockReturnValue(1800);
  renderRoute("/jobs", backend().routes);
  fireEvent.click(await screen.findByRole("link", { name: "Two" }));
  await screen.findByRole("link", { name: "Back to Jobs" });
  fireEvent.click(link("All Jobs"));
  await screen.findByRole("link", { name: "Two" });
  fireEvent.click(link("Companies"));
  act(() => browser.back());
  await screen.findByRole("link", { name: "Two" });

  expect(scroll).not.toHaveBeenCalledWith(0, 1800);
});

test("keeps System out of the main navigation", async () => {
  renderRoute("/jobs", (router) => {
    backend().routes(router);
    router.service(PipelineService, { getPipelineStatus: () => ({}) });
    router.service(SystemService, {
      getStatus: () => ({ version: "v9", databaseReachable: true, schemaVersion: 4n }),
    });
  });

  const nav = screen.getByRole("navigation", { name: "Main" });
  expect(within(nav).queryByRole("link", { name: /System|Pipeline/ })).toBeNull();
  expect(link("System").getAttribute("href")).toBe("/pipeline");
  fireEvent.click(link("System"));
  expect(await screen.findByText("Rexxar v9, database schema 4")).toBeDefined();
});

test.each(["Failed to fetch", "HTTP 502"])(
  "says in one box that the server is down (%s)",
  async (message) => {
    const fail = (): never => {
      throw new ConnectError(message, message === "HTTP 502" ? Code.Unavailable : Code.Unknown);
    };
    renderRoute("/jobs", ({ service }) => {
      service(SystemService, { getStatus: fail });
      service(RuleSetService, { listRuleSets: fail });
      service(JobService, { listJobs: fail });
    });

    await screen.findByText("Not connected");
    await waitFor(() => expect(screen.getAllByRole("alert")).toHaveLength(1));
    const alert = screen.getByRole("alert").textContent;
    expect(alert).toContain("Cannot reach Rexxar. Is the server running?");
    expect(alert).not.toContain("[");
  },
);

test("says once on System that the server is down", async () => {
  const fail = (): never => {
    throw new ConnectError("Failed to fetch", Code.Unknown);
  };
  renderRoute("/pipeline", ({ service }) => {
    service(PipelineService, { getPipelineStatus: fail, listDeadWorkItems: fail });
  });

  await waitFor(() => expect(screen.getAllByRole("alert")).toHaveLength(1));
});

test.each([
  [0, "today"],
  [1, "1 day ago"],
  [3, "3 days ago"],
])("shows an age of %i days as %j", async (days, text) => {
  const ageBasisTime = timestampFromDate(new Date(Date.now() - days * 86_400_000 - 1000));
  renderRoute("/jobs", ({ service }) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, { listJobs: () => ({ jobs: [job(1n, "One", { ageBasisTime })] }) });
  });

  expect((await screen.findByRole("article")).textContent).toContain(text);
});

test.each([
  ["/jobs", "All Jobs"],
  ["/", "Inbox"],
  ["/jobs/1", "One"],
  ["/companies", "Companies"],
  ["/pipeline", "System"],
])("names the page %s %j", async (path, title) => {
  renderRoute(path, backend().routes);

  await waitFor(() => expect(document.title).toBe(`${title} · Rexxar Jobhunter`));
});

test("has a link that skips to the content", async () => {
  renderRoute("/jobs?sort=age", backend().routes);
  const skip = link("Skip to content");
  expect(document.querySelector("a")).toBe(skip);

  fireEvent.click(skip);

  expect(document.activeElement).toBe(screen.getByRole("main"));
  expect(browser.location).toBe("/jobs?sort=age");
});
