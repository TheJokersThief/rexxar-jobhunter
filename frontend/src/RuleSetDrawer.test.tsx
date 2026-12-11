// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampNow } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { App } from "./App";
import { JobService, type ListJobsRequest, RuleOutcome } from "./gen/rexxar/job/v1/job_pb";
import {
  CategoryDimension,
  RedFlagSeverity,
  type Rule,
  RuleKind,
  type RuleSchema,
} from "./gen/rexxar/rules/v1/rules_pb";
import {
  RuleSetService,
  type SavedRuleSet,
  SavedRuleSetSchema,
} from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { SystemService } from "./gen/rexxar/system/v1/system_pb";
import { Theme } from "./testApp";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const weight = (points: number, value: string): MessageInitShape<typeof RuleSchema> => ({
  kind: RuleKind.WEIGHT,
  weight: points,
  criterion: { case: "title", value: { values: [value] } },
});

function ruleSet(
  id: bigint,
  name: string,
  rules: MessageInitShape<typeof RuleSchema>[],
  fields: { isDefault?: boolean; loadError?: string } = {},
) {
  return create(SavedRuleSetSchema, {
    id,
    name,
    ruleSet: fields.loadError ? undefined : { name, schemaVersion: 1, rules },
    ...fields,
  });
}

let location = "";
function Location() {
  const { search } = useLocation();
  location = search;
  return null;
}

// A backend that keeps the Rule Sets in memory and records the calls.
function renderApp({
  sets = [ruleSet(1n, "Main", [weight(20, "staff")], { isDefault: true })],
  path = "/jobs",
  listJobs,
  updateError,
  hold,
  deleteError,
}: {
  updateError?: ConnectError;
  // Delays the answer of a create or an update.
  hold?: Promise<void>;
  deleteError?: ConnectError;
  sets?: SavedRuleSet[];
  path?: string;
  listJobs?: (request: ListJobsRequest) => object | Promise<object>;
} = {}) {
  const requests: ListJobsRequest[] = [];
  const calls = {
    update: [] as { id: bigint; name: string; rules: Rule[] }[],
  };
  const transport = createRouterTransport(({ service }) => {
    service(SystemService, { getStatus: () => ({}) });
    service(JobService, {
      listJobs: (request) => {
        // The navigation counts the New Jobs with a request of its own.
        if (request.newOnly) return {};
        requests.push(request);
        return listJobs
          ? listJobs(request)
          : {
              totalCount: 1,
              ruleSetId: request.ruleSet.case === "ruleSetId" ? request.ruleSet.value : 0n,
              jobs: [{ id: 1n, title: "Platform Engineer", companyName: "Acme" }],
            };
      },
    });
    service(RuleSetService, {
      listRuleSets: () => ({ ruleSets: sets }),
      createRuleSet: async ({ ruleSet: body }) => {
        await hold;
        const created = ruleSet(9n, body?.name ?? "", body?.rules ?? [], {
          isDefault: sets.length === 0,
        });
        sets = [...sets, created];
        return { ruleSet: created };
      },
      updateRuleSet: async ({ id, ruleSet: body }) => {
        await hold;
        if (updateError) throw updateError;
        calls.update.push({ id, name: body?.name ?? "", rules: body?.rules ?? [] });
        sets = sets.map((set) =>
          set.id === id
            ? ruleSet(id, body?.name ?? "", body?.rules ?? [], { isDefault: set.isDefault })
            : set,
        );
        return { ruleSet: sets.find((set) => set.id === id) };
      },
      deleteRuleSet: ({ id }) => {
        if (deleteError) throw deleteError;
        sets = sets.filter((set) => set.id !== id);
        return {};
      },
      setDefaultRuleSet: ({ id }) => {
        sets = sets.map((set) => ({ ...set, isDefault: set.id === id }));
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
  return { requests, calls };
}

const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
const click = (name: string) => fireEvent.click(button(name));
const type = (label: string | RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

async function openCollapsed() {
  await screen.findByRole("article");
  click("Edit rules");
}

const toggles = () =>
  within(screen.getByRole("list", { name: "Rules" })).queryAllByRole<HTMLButtonElement>("button", {
    expanded: false,
  });

// Opens the editor with every Rule expanded.
async function openEditor() {
  await openCollapsed();
  for (const toggle of toggles()) fireEvent.click(toggle);
}

// The Rules of the last request that previewed an unsaved definition.
function previewed(requests: ListJobsRequest[]) {
  const choice = requests.at(-1)?.ruleSet;
  return choice?.case === "definition" ? choice.value.rules : undefined;
}

test("previews an edited Rule only after the debounce", async () => {
  const { requests } = renderApp();
  await openEditor();
  expect(requests.at(-1)?.ruleSet).toEqual({ case: "ruleSetId", value: 1n });
  const sent = requests.length;

  type(/Title words/, "senior");
  type(/Title words/, "principal");
  expect(requests.length).toBe(sent);
  expect(screen.getByRole("status").textContent).toContain("Updating preview");

  await waitFor(() => expect(previewed(requests)).toBeDefined());
  expect(requests.length).toBe(sent + 1);
  expect(previewed(requests)?.[0]?.criterion.value).toMatchObject({ values: ["principal"] });
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe("1 match · top: Platform Engineer (Acme)"),
  );
});

test("keeps the previous results while the preview loads", async () => {
  let release = () => {};
  // Made before the request, because "Updating…" can show before the request
  // reaches the backend. A release at that time must not be lost.
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  renderApp({
    listJobs: async (request) => {
      if (request.ruleSet.case === "definition") {
        await hold;
        return { jobs: [{ id: 2n, title: "Preview Job" }], totalCount: 1 };
      }
      return { jobs: [{ id: 1n, title: "Saved Job" }], totalCount: 1, ruleSetId: 1n };
    },
  });
  await openEditor();
  type(/Title words/, "x");

  await screen.findByText("Updating…");
  expect(screen.getByRole("article").textContent).toContain("Saved Job");
  release();
  await waitFor(() => expect(screen.getByRole("article").textContent).toContain("Preview Job"));
});

test("starts again at the first page when the Rules change", async () => {
  renderApp({ path: "/jobs?rules=1&page=t2" });
  await openEditor();

  type("Weight", "30");

  expect(location).toBe("?rules=1");
});

type Case = [string, () => void, object];
const editors: Case[] = [
  ["age", () => type("Maximum age in days", "7"), { maxDays: 7 }],
  [
    "location",
    () => {
      type(/^Countries/, "Ireland\n Germany ");
      type(/^Cities/, "Dublin");
      type(/^Location text/, "Remote, EU");
      fireEvent.click(screen.getByLabelText("allow remote"));
    },
    {
      countries: ["Ireland", "Germany"],
      cities: ["Dublin"],
      texts: ["Remote, EU"],
      allowRemote: true,
    },
  ],
  [
    "title",
    () => {
      type(/Title words/, "lead");
      fireEvent.click(screen.getByLabelText("match titles that do not contain them"));
    },
    { values: ["lead"], notContains: true },
  ],
  [
    "salary",
    () => {
      type(/Minimum yearly salary/, "90000");
      type("Currency", "eur");
    },
    { minAmount: 90000n, currency: "EUR" },
  ],
  [
    "category",
    () => {
      type("Category", String(CategoryDimension.MATURITY));
      fireEvent.click(screen.getByLabelText("startup"));
    },
    { dimension: CategoryDimension.MATURITY, values: ["startup"] },
  ],
  [
    "redFlag",
    () => type("Minimum severity", String(RedFlagSeverity.WARN)),
    { match: { case: "minSeverity", value: RedFlagSeverity.WARN } },
  ],
  [
    "redFlag",
    () => {
      type("Match by", "id");
      type("Flag id", "rockstar");
    },
    { match: { case: "flagId", value: "rockstar" } },
  ],
];

test.each(editors)("edits a %s Rule", async (kind, edit, expected) => {
  const { requests } = renderApp({ sets: [] });
  await openEditor();
  click("Add Rule");
  type("Type", kind);
  edit();

  await waitFor(() => expect(previewed(requests)?.[0]?.criterion.value).toMatchObject(expected));
  expect(previewed(requests)?.[0]?.criterion.case).toBe(kind);
});

test("explains include unknown for the mode of the Rule", async () => {
  const { requests } = renderApp();
  await openEditor();
  const box = screen.getByLabelText("include unknown");
  const help = () => document.getElementById(box.getAttribute("aria-describedby") ?? "");

  type("Mode", String(RuleKind.REQUIRE));
  expect(help()?.textContent).toBe("Also keeps Jobs with unknown values.");
  type("Mode", String(RuleKind.EXCLUDE));
  expect(help()?.textContent).toBe("Also drops Jobs with unknown values.");
  expect(screen.queryByLabelText("Weight")).toBeNull();
  fireEvent.click(box);

  await waitFor(() =>
    expect(previewed(requests)?.[0]).toMatchObject({
      kind: RuleKind.EXCLUDE,
      includeUnknown: true,
      weight: 0,
    }),
  );
});

test("does not send an incomplete Rule, and says why", async () => {
  const { requests } = renderApp();
  await openEditor();
  const sent = requests.length;

  type("Weight", "0");

  expect(screen.getByText("Enter a weight: a whole number that is not 0.")).toBeDefined();
  expect(screen.getByRole("status").textContent).toContain("Preview paused");
  expect(button("Save").disabled).toBe(true);
  type("Type", "salary");
  type("Weight", "5");
  type(/Minimum yearly salary/, "100");
  expect(screen.getByText(/three letter currency code/)).toBeDefined();
  await new Promise((resolve) => setTimeout(resolve, 600));
  expect(requests.length).toBe(sent);
});

test("saves the edits", async () => {
  const { calls, requests } = renderApp();
  await openEditor();
  expect(button("Save").disabled).toBe(true);

  type("Weight", "35");
  type("Name", " Renamed ");
  click("Save");

  await waitFor(() => expect(screen.queryByText("Unsaved changes")).toBeNull());
  expect(calls.update).toMatchObject([{ id: 1n, name: "Renamed", rules: [{ weight: 35 }] }]);
  expect(screen.getByRole("option", { name: "Renamed (default)" })).toBeDefined();
  expect(requests.at(-1)?.ruleSet.case).toBe("ruleSetId");
});

test("discards the edits", async () => {
  const { calls, requests } = renderApp();
  await openEditor();
  type("Weight", "35");
  await waitFor(() => expect(previewed(requests)).toBeDefined());

  click("Discard changes");

  expect(screen.getByLabelText<HTMLInputElement>("Weight").value).toBe("20");
  expect(screen.queryByText("Unsaved changes")).toBeNull();
  expect(calls.update).toEqual([]);
});

test("creates the first Rule Set from an unsaved one", async () => {
  renderApp({ sets: [] });
  await openEditor();
  expect(screen.queryByLabelText("Rule Set")).toBeNull();
  click("Add Rule");
  type(/Title words/, "go");
  expect(button("Save").disabled).toBe(true);
  type("Name", "First");
  click("Save");

  await screen.findByRole("option", { name: "First (default)" });
  // The router applies a URL change in a transition, which can be later than the list.
  await waitFor(() => expect(location).toBe("?rules=9"));
});

const two = () => [
  ruleSet(1n, "Main", [weight(20, "staff")], { isDefault: true }),
  ruleSet(2n, "Other", [weight(5, "go")]),
];

test("picks a Rule Set, keeps it in the URL and makes it the default", async () => {
  const { requests } = renderApp({ sets: two() });
  await openEditor();

  type("Rule Set", "2");
  expect(location).toBe("?rules=2");
  await waitFor(() => expect(requests.at(-1)?.ruleSet).toEqual({ case: "ruleSetId", value: 2n }));
  click("Set as default");

  await screen.findByRole("option", { name: "Other (default)" });
  expect(button("Is the default").disabled).toBe(true);
});

test("deletes a Rule Set after a confirmation", async () => {
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
  renderApp({ sets: two(), path: "/jobs?rules=2" });
  await openEditor();

  click("Delete Rule Set");
  expect(screen.getByRole("option", { name: "Other" })).toBeDefined();
  confirm.mockReturnValue(true);
  click("Delete Rule Set");

  // The router applies a URL change in a transition. This backend answers with no
  // network delay, so the new list can show before the new URL.
  await waitFor(() => {
    expect(screen.queryByRole("option", { name: "Other" })).toBeNull();
    expect(location).toBe("");
  });
});

test("shows a Rule Set that does not load, and deletes it", async () => {
  vi.spyOn(window, "confirm").mockReturnValue(true);
  const { requests } = renderApp({
    sets: [ruleSet(3n, "Old", [], { loadError: "schema version 2 is not 1" })],
    path: "/jobs?rules=3",
  });

  expect((await screen.findByRole("alert")).textContent).toContain("schema version 2 is not 1");
  expect(requests).toEqual([]);
  click("Delete Rule Set");

  await screen.findByRole("article");
  expect(screen.queryByRole("alert")).toBeNull();
});

test("shows why the Jobs of a Rule Set cannot load", async () => {
  renderApp({
    listJobs: () => {
      throw new ConnectError("no Rule Set has this id", Code.NotFound);
    },
    path: "/jobs?rules=44",
  });

  expect((await screen.findByRole("alert")).textContent).toContain("no Rule Set has this id");
  expect(screen.getByLabelText("Rule Set")).toBeDefined();
});

test("shows why a Rule Set action failed, and keeps the edits", async () => {
  renderApp({
    updateError: new ConnectError("another Rule Set has this name", Code.AlreadyExists),
  });
  await openEditor();
  type("Name", "Taken");
  click("Save");

  expect((await screen.findByRole("alert")).textContent).toContain(
    "another Rule Set has this name",
  );
  expect(screen.getByLabelText<HTMLInputElement>("Name").value).toBe("Taken");
});

test("closes the editor with Escape and returns the focus", async () => {
  renderApp();
  await openEditor();
  const drawer = screen.getByRole("complementary", { name: "Rule Set editor" });
  expect(document.activeElement).toBe(drawer);

  fireEvent.keyDown(drawer, { key: "Escape" });

  expect(screen.queryByRole("complementary")).toBeNull();
  expect(document.activeElement).toBe(button("Edit rules"));
});

test("shows the Score, the chips and the New badge of the server", async () => {
  const unknownSalary: MessageInitShape<typeof RuleSchema> = {
    kind: RuleKind.WEIGHT,
    weight: 30,
    criterion: { case: "salary", value: {} },
  };
  renderApp({
    sets: [
      ruleSet(
        1n,
        "Main",
        [
          weight(20, "staff"),
          weight(-5, "sales"),
          weight(7, "none"),
          unknownSalary,
          { kind: RuleKind.REQUIRE, criterion: { case: "age", value: { maxDays: 9 } } },
          { ...unknownSalary, includeUnknown: true },
        ],
        { isDefault: true },
      ),
    ],
    listJobs: () => ({
      ruleSetId: 1n,
      jobs: [
        {
          id: 1n,
          title: "Staff",
          score: 45n,
          isNew: true,
          matches: [
            { outcome: RuleOutcome.MATCHED, applied: true, points: 20 },
            { outcome: RuleOutcome.MATCHED, applied: true, points: -5 },
            { outcome: RuleOutcome.NOT_MATCHED },
            { outcome: RuleOutcome.UNKNOWN },
            { outcome: RuleOutcome.MATCHED, applied: true },
            { outcome: RuleOutcome.UNKNOWN, applied: true, points: 30 },
          ],
        },
        { id: 2n, title: "Seen", firstSeenTime: timestampNow() },
      ],
    }),
  });

  const [first, second] = await screen.findAllByRole("article");
  expect(screen.getAllByTitle("Score")[0]?.textContent).toBe("45");
  const chips = within(within(first as HTMLElement).getByRole("list", { name: "Rule matches" }));
  expect(chips.getAllByRole("listitem").map((chip) => chip.textContent)).toEqual([
    '+20 title has "staff"',
    '-5 title has "sales"',
    "? salary listed",
    "+30 salary listed ?",
  ]);
  // The class lets a long Rule wrap.
  for (const chip of chips.getAllByRole("listitem")) expect(chip.className).toContain("chip");
  expect(first?.textContent).toContain("New");
  expect(second?.textContent).not.toContain("New");
});

test("says when no Job matches the Rules", async () => {
  renderApp({ listJobs: () => ({ ruleSetId: 1n }) });

  expect(await screen.findByText("No Jobs match these Rules")).toBeDefined();
});

test("does not allow a switch of Rule Set while a save is running", async () => {
  let release = () => {};
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  renderApp({ sets: two(), hold });
  await openEditor();
  type("Weight", "35");
  click("Save");

  const select = screen.getByLabelText<HTMLSelectElement>("Rule Set");
  await waitFor(() => expect(select.disabled).toBe(true));
  release();
  await waitFor(() => expect(select.disabled).toBe(false));
});

test("keeps a URL change that happens while a new Rule Set saves", async () => {
  let release = () => {};
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  renderApp({ sets: [], hold });
  await openEditor();
  type("Name", "First");
  click("Save");

  fireEvent.click(screen.getByLabelText("closed"));
  release();

  await screen.findByRole("option", { name: "First (default)" });
  await waitFor(() => expect(location).toBe("?closed=1&rules=9"));
});

test.each(["abc", "", "-1", "1.5"])('reads "rules=%s" as the default Rule Set', async (value) => {
  const { requests } = renderApp({ path: `/jobs?rules=${value}` });
  await openEditor();

  expect(screen.getByLabelText<HTMLSelectElement>("Rule Set").value).toBe("1");
  expect(screen.getByLabelText<HTMLInputElement>("Name").value).toBe("Main");
  expect(requests.at(-1)?.ruleSet).toEqual({ case: "ruleSetId", value: 1n });
});

test("does not edit a Rule Set that the URL names and that is not there", async () => {
  renderApp({ path: "/jobs?rules=44" });
  await screen.findByRole("article");

  expect(button("Edit rules").disabled).toBe(true);
});

test("shows why a broken Rule Set cannot be deleted while the editor is open", async () => {
  vi.spyOn(window, "confirm").mockReturnValue(true);
  renderApp({
    sets: [...two(), ruleSet(3n, "Old", [], { loadError: "bad" })],
    deleteError: new ConnectError("cannot delete", Code.Internal),
  });
  await openEditor();
  type("Rule Set", "3");
  click("Delete Rule Set");

  await screen.findByText(/cannot delete/);
});

// Not the Remove button of the same Rule.
const summary = (name: RegExp) =>
  screen
    .getAllByRole<HTMLButtonElement>("button", { name })
    .find((found) => found.hasAttribute("aria-expanded")) as HTMLButtonElement;
const expanded = (name: RegExp) => summary(name).getAttribute("aria-expanded");

test("shows each saved Rule as one line that expands and collapses", async () => {
  const rules = [weight(20, "staff"), weight(-5, "sales")];
  renderApp({ sets: [ruleSet(1n, "Main", rules, { isDefault: true })] });
  await openCollapsed();

  expect(toggles().map((toggle) => toggle.textContent)).toEqual([
    '+20  title has "staff"',
    '-5  title has "sales"',
  ]);
  expect(screen.queryByLabelText("Weight")).toBeNull();
  fireEvent.click(summary(/staff/));
  fireEvent.click(summary(/sales/));
  expect(screen.getAllByLabelText("Weight")).toHaveLength(2);

  fireEvent.change(screen.getAllByLabelText("Weight")[0] as HTMLElement, {
    target: { value: "35" },
  });
  fireEvent.click(summary(/staff/));
  expect(expanded(/staff/)).toBe("false");
  expect(summary(/staff/).textContent).toBe('+35  title has "staff"');
  fireEvent.click(summary(/staff/));
  expect(screen.getAllByLabelText<HTMLInputElement>("Weight")[0]?.value).toBe("35");
});

test("names a Rule, and uses the name in the editor", async () => {
  const { calls, requests } = renderApp();
  await openEditor();
  const sent = requests.length;

  type("Rule name (optional)", " Seniority ");

  expect(summary(/Seniority/).textContent).toBe('+20 Seniority title has "staff"');
  expect(button("Remove Rule: Seniority")).toBeDefined();
  // A name changes no match, so there is nothing to preview.
  await new Promise((resolve) => setTimeout(resolve, 600));
  expect(requests.length).toBe(sent);
  click("Save");
  await waitFor(() => expect(calls.update).toMatchObject([{ rules: [{ name: "Seniority" }] }]));
});

test("keeps the page when only the name of a Rule changes", async () => {
  renderApp({ path: "/jobs?rules=1&page=t2" });
  await openEditor();

  type("Rule name (optional)", "Seniority");

  expect(location).toBe("?rules=1&page=t2");
});

test("names the Rule in the match chips", async () => {
  renderApp({
    sets: [
      ruleSet(1n, "Main", [{ ...weight(20, "staff"), name: "Seniority" }], { isDefault: true }),
    ],
    listJobs: () => ({
      ruleSetId: 1n,
      jobs: [{ id: 1n, matches: [{ outcome: RuleOutcome.MATCHED, applied: true, points: 20 }] }],
    }),
  });

  const chips = await screen.findByRole("list", { name: "Rule matches" });
  expect(chips.textContent).toBe("+20 Seniority");
});

test("opens a new Rule, and never hides a Rule with an error", async () => {
  renderApp();
  await openCollapsed();
  click("Add Rule");
  const added = () => summary(/title (Rule|has "go")/);
  expect(added().getAttribute("aria-expanded")).toBe("true");

  fireEvent.click(added());
  expect(added().getAttribute("aria-expanded")).toBe("true");
  expect(screen.getByText("Enter a title word.")).toBeDefined();

  // A fix keeps the Rule open, and then the user can collapse it.
  type(/Title words/, "go");
  expect(added().getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(added());
  expect(added().getAttribute("aria-expanded")).toBe("false");
});

const handle = () => screen.getByRole("separator", { name: "Width of the Rule Set editor" });
const width = () => handle().getAttribute("aria-valuenow");

test("resizes the drawer with the keyboard and remembers the width", async () => {
  localStorage.clear();
  renderApp();
  await openCollapsed();
  expect(width()).toBe("420");

  fireEvent.keyDown(handle(), { key: "ArrowLeft" });
  expect(width()).toBe("436");
  fireEvent.keyDown(handle(), { key: "Home" });
  fireEvent.keyDown(handle(), { key: "ArrowRight" });
  expect(width()).toBe(handle().getAttribute("aria-valuemin"));
  fireEvent.keyDown(handle(), { key: "End" });
  const widest = width();
  expect(widest).toBe(handle().getAttribute("aria-valuemax"));

  click("Close");
  click("Edit rules");
  expect(width()).toBe(widest);
  expect(screen.getByRole("complementary").style.getPropertyValue("--drawer-width")).toBe(
    `${widest}px`,
  );
  localStorage.clear();
});
