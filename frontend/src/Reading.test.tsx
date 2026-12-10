// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import type { ConnectRouter } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import {
  GetJobResponseSchema,
  JobSchema,
  JobService,
  RuleMatchSchema,
  RuleOutcome,
} from "./gen/rexxar/job/v1/job_pb";
import { RuleKind, RuleSchema } from "./gen/rexxar/rules/v1/rules_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { browser, renderRoute, wideScreen } from "./testApp";

const job = (id: bigint, title: string, fields: MessageInitShape<typeof JobSchema> = {}) =>
  create(JobSchema, {
    id,
    title,
    companyName: "Acme",
    url: `https://example.com/${id}`,
    ...fields,
  });

const title = (value: string) =>
  create(RuleSchema, {
    kind: RuleKind.WEIGHT,
    weight: 10,
    criterion: { case: "title", value: { values: [value] } },
  });

const match = (outcome: RuleOutcome, points = 0) =>
  create(RuleMatchSchema, { outcome, applied: points !== 0, points });

// Three Jobs that obey Ignore and the Shortlist.
// shortlist starts with every Job on it, and lists only those.
function backend({ shortlist = false } = {}) {
  const ignored = new Set<bigint>();
  const starred = new Set<bigint>(shortlist ? [1n, 2n, 3n] : []);
  const calls: string[] = [];
  const asked: bigint[] = [];
  const gate = { star: Promise.resolve() };
  const all = () =>
    [job(1n, "One"), job(2n, "Two"), job(3n, "Three")]
      .filter((j) => !ignored.has(j.id))
      .map((j) => ({ ...j, starred: starred.has(j.id) }))
      .filter((j) => !shortlist || j.starred);
  const routes = ({ service }: ConnectRouter) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: () => ({ jobs: all(), totalCount: all().length }),
      getJob: ({ id, ruleSetId }) => {
        asked.push(ruleSetId);
        return create(GetJobResponseSchema, {
          job: {
            ...job(id, ["", "One", "Two", "Three"][Number(id)] ?? ""),
            starred: starred.has(id),
            ignored: ignored.has(id),
            score: 10n,
            matches: [
              match(RuleOutcome.MATCHED, 10),
              match(RuleOutcome.NOT_MATCHED),
              match(RuleOutcome.UNKNOWN),
            ],
          },
          ruleSetId: 4n,
          rules: [title("go"), title("rust"), title("zig")],
          description: `About job ${id}`,
        });
      },
      setJobIgnored: (r) => {
        calls.push(`ignore ${r.id} ${r.ignored}`);
        if (r.ignored) ignored.add(r.id);
        else ignored.delete(r.id);
        return {};
      },
      setJobStarred: async (r) => {
        await gate.star;
        calls.push(`star ${r.id} ${r.starred}`);
        if (r.starred) starred.add(r.id);
        else starred.delete(r.id);
        return {};
      },
    });
  };
  return { routes, calls, asked, gate };
}

const pane = () => screen.getByRole("complementary", { name: "Reading pane" });
const shows = (name: string) =>
  waitFor(() => expect(within(pane()).getByRole("heading", { level: 2 }).textContent).toBe(name));
const press = (key: string, target: Element = document.body, init = {}) =>
  fireEvent.keyDown(target, { key, ...init });

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

test("explains the Score, one line for each Rule", async () => {
  const { routes, asked } = backend();
  renderRoute("/jobs/1?rules=4", routes);

  const why = await screen.findByRole("region", { name: "Why this Score" });
  const lines = within(why)
    .getAllByRole("listitem")
    .map((li) => li.textContent);
  expect(lines).toEqual([
    '✓Matched: title has "go"+10',
    '✕Not matched: title has "rust"0',
    '?Unknown: title has "zig"0',
  ]);
  expect(within(why).getByRole("heading").textContent).toBe("Why this Score: 10");
  expect(asked).toEqual([4n]);
  expect(document.body.textContent).not.toContain("Not given");
});

test("puts the decision before the description, and the rest closed after it", async () => {
  renderRoute("/jobs/1", backend().routes);
  await screen.findByRole("region", { name: "Why this Score" });

  const text = document.querySelector("article")?.textContent ?? "";
  const at = [
    "One",
    "Acme",
    "Not for me",
    "Why this Score",
    "About job 1",
    "History",
    "Correct",
  ].map((part) => text.indexOf(part));
  expect(at).toEqual([...at].sort((a, b) => a - b));
  expect(at[0]).toBeGreaterThanOrEqual(0);
  for (const details of document.querySelectorAll("details")) expect(details.open).toBe(false);
});

describe("wide", () => {
  let restore = () => {};
  beforeEach(() => {
    restore = wideScreen();
  });
  afterEach(() => restore());

  test.each(["/", "/shortlist", "/jobs"])("reads the first Job of %s beside it", async (path) => {
    renderRoute(path, backend().routes);

    await shows("One");
  });

  test("selects a Job in the URL, by click or link", async () => {
    renderRoute("/jobs?job=2", backend().routes);
    await shows("Two");
    expect(screen.getAllByRole("article")[0]?.closest("[aria-current]")).toBeNull();

    fireEvent.click(await screen.findByRole("link", { name: "Three" }));

    await shows("Three");
    expect(browser.location).toBe("/jobs?job=3");
  });

  test("moves with j and k, and stays at the ends", async () => {
    renderRoute("/jobs", backend().routes);
    await shows("One");

    press("k");
    press("j");
    await shows("Two");
    expect(browser.location).toBe("/jobs?job=2");
    expect(document.activeElement).toBe(screen.getByRole("link", { name: "Two" }));
    press("j");
    await shows("Three");
    press("j");
    press("k");
    await shows("Two");
  });

  test("selects the next Job after x, and u brings the Job back", async () => {
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    await shows("One");

    press("x");

    await shows("Two");
    await screen.findByText('Marked "One" not for me.');
    await waitFor(() => expect(screen.queryByRole("link", { name: "One" })).toBeNull());
    press("u");
    await screen.findByRole("link", { name: "One" });
    expect(calls).toEqual(["ignore 1 true", "ignore 1 false"]);
  });

  test("selects the Job before when the last one goes", async () => {
    renderRoute("/jobs?job=3", backend().routes);
    await shows("Three");
    await screen.findByRole("link", { name: "Three" });

    fireEvent.click(within(pane()).getByRole("button", { name: "Not for me: Three" }));

    await shows("Two");
  });

  test("shortlists with s, and u undoes it", async () => {
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    await shows("One");

    press("s");

    await screen.findByText('Added "One" to your Shortlist.');
    press("u");
    await waitFor(() => expect(calls).toEqual(["star 1 true", "star 1 false"]));
  });

  test("moves the focus with the selection after u", async () => {
    renderRoute("/jobs", backend().routes);
    await shows("One");
    press("x");
    await shows("Two");
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole("link", { name: "Two" })),
    );

    press("u");

    await shows("One");
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole("link", { name: "One" })),
    );
  });

  test("selects the Job in the place of one that leaves the Shortlist", async () => {
    const { routes, calls } = backend({ shortlist: true });
    renderRoute("/shortlist?job=2", routes);
    await shows("Two");
    await screen.findByRole("link", { name: "Two" });

    press("s");

    await shows("Three");
    press("u");
    await shows("Two");
    expect(calls).toEqual(["star 2 false", "star 2 true"]);
  });

  test("keeps a change of the URL that is made while a decision runs", async () => {
    const { routes, gate } = backend();
    let done = () => {};
    renderRoute("/jobs", routes);
    await shows("One");
    press("s");
    await screen.findByText('Added "One" to your Shortlist.');
    press("s");
    await screen.findByText('Removed "One" from your Shortlist.');
    gate.star = new Promise((resolve) => {
      done = resolve;
    });

    press("u");
    press("j");
    await shows("Two");
    fireEvent.click(screen.getByRole("link", { name: "Shortlist" }));
    done();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(browser.location).toBe("/shortlist");
  });

  test("does not explain the Score of unsaved Rules", async () => {
    renderRoute("/jobs?rules=new", backend().routes);
    await shows("One");

    expect(within(pane()).queryByRole("region", { name: "Why this Score" })).toBeNull();
    expect(within(pane()).getByText(/Save the Rules to see why/)).toBeDefined();
  });

  test("keeps the focus when the help closes", async () => {
    renderRoute("/jobs", backend().routes);
    await shows("One");
    const opener = screen.getByRole("button", { name: "Keys (?)" });
    fireEvent.click(opener);

    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Close" }));

    expect(document.activeElement).toBe(opener);
  });

  test("opens the posting with o", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    renderRoute("/jobs", backend().routes);
    await shows("One");

    press("o");

    expect(open).toHaveBeenCalledWith("https://example.com/1", "_blank", "noopener,noreferrer");
  });

  test("shows the keys with ?, and Escape closes them", async () => {
    renderRoute("/jobs", backend().routes);
    await shows("One");

    press("?");
    expect(screen.getByRole("dialog", { name: "Keyboard keys" })).toBeDefined();
    press("Escape");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  test("ignores keys in a form field and with a modifier", async () => {
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    await shows("One");

    press("x", screen.getByRole("combobox", { name: "Sort" }));
    press("x", screen.getByRole("checkbox", { name: "closed" }));
    press("x", document.body, { ctrlKey: true });
    press("x", document.body, { metaKey: true });
    press("x", document.body, { repeat: true });
    press("j", screen.getByRole("combobox", { name: "Sort" }));

    await shows("One");
    expect(calls).toEqual([]);
  });
});

describe("narrow", () => {
  const open = async () => {
    const server = backend();
    renderRoute("/jobs", server.routes);
    fireEvent.click(await screen.findByRole("link", { name: "One" }));
    await heading("One");
    expect(screen.getByText("1 of 3")).toBeDefined();
    return server;
  };
  const bar = () => screen.getByRole("group", { name: "Decide" });
  const heading = (name: string) => screen.findByRole("heading", { name, level: 2 });

  test("has no reading pane and no keys", async () => {
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    await screen.findByRole("link", { name: "One" });

    press("x");

    expect(screen.queryByRole("complementary")).toBeNull();
    expect(calls).toEqual([]);
  });

  test("goes to the next Job after a decision, and Undo goes back", async () => {
    const { calls } = await open();

    fireEvent.click(within(bar()).getByRole("button", { name: "Not for me: One" }));
    await heading("Two");
    expect(screen.getByText("2 of 3")).toBeDefined();
    fireEvent.click(within(bar()).getByRole("button", { name: "Shortlist Two" }));
    await heading("Three");
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));

    await heading("Two");
    expect(calls).toEqual(["ignore 1 true", "star 2 true", "star 2 false"]);
    expect(screen.getByRole("link", { name: "Back to Jobs" })).toBeDefined();
  });

  test("focuses the title of the first Job when Undo goes back to it", async () => {
    await open();
    fireEvent.click(within(bar()).getByRole("button", { name: "Not for me: One" }));
    await heading("Two");

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));

    await waitFor(async () => expect(document.activeElement).toBe(await heading("One")));
  });

  test("stays on the list when a decision ends after the user went back", async () => {
    const { gate } = await open();
    let done = () => {};
    gate.star = new Promise((resolve) => {
      done = resolve;
    });
    fireEvent.click(within(bar()).getByRole("button", { name: "Shortlist One" }));

    fireEvent.click(screen.getByRole("link", { name: "Back to Jobs" }));
    await screen.findByRole("link", { name: "Two" });
    done();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(browser.location).toBe("/jobs");
  });

  test("does not decide on a swipe that moves a zoomed page", async () => {
    vi.stubGlobal("visualViewport", { scale: 2 });
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    const card = (await screen.findByRole("link", { name: "Two" })).closest("article");
    if (!card) throw new Error("no card");

    fireEvent.pointerDown(card, { pointerId: 1, pointerType: "touch", clientX: 200, clientY: 1 });
    fireEvent.pointerUp(card, { pointerId: 1, pointerType: "touch", clientX: 50, clientY: 1 });
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(calls).toEqual([]);
    vi.unstubAllGlobals();
  });

  test("hides the filters behind one button", async () => {
    renderRoute("/jobs", backend().routes);
    const button = await screen.findByRole("button", { name: "Filter" });
    expect(button.getAttribute("aria-expanded")).toBe("false");

    fireEvent.click(button);

    expect(button.getAttribute("aria-expanded")).toBe("true");
  });

  test.each([
    ["right", 120, "star 2 true"],
    ["left", -120, "ignore 2 true"],
  ])("decides with a swipe %s on a card", async (_, dx, call) => {
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    const card = (await screen.findByRole("link", { name: "Two" })).closest("article");
    if (!card) throw new Error("no card");
    const at = (x: number, y: number) => ({
      pointerId: 1,
      pointerType: "touch",
      clientX: x,
      clientY: y,
    });

    fireEvent.pointerDown(card, at(200, 100));
    fireEvent.pointerUp(card, at(200 + dx, 110));

    await waitFor(() => expect(calls).toEqual([call]));
  });

  test.each([
    ["a mouse", "mouse", 120, 0],
    ["a scroll", "touch", 90, 80],
    ["a short move", "touch", 30, 0],
  ])("does not decide on %s", async (_, pointerType, dx, dy) => {
    const { routes, calls } = backend();
    renderRoute("/jobs", routes);
    const card = (await screen.findByRole("link", { name: "Two" })).closest("article");
    if (!card) throw new Error("no card");

    fireEvent.pointerDown(card, { pointerId: 1, pointerType, clientX: 200, clientY: 100 });
    fireEvent.pointerUp(card, { pointerId: 1, pointerType, clientX: 200 + dx, clientY: 100 + dy });
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(calls).toEqual([]);
  });
});
