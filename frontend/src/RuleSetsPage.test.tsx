// @vitest-environment jsdom
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import type { ConnectRouter } from "@connectrpc/connect";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleKind } from "./gen/rexxar/rules/v1/rules_pb";
import {
  RuleSetService,
  type SavedRuleSet,
  SavedRuleSetSchema,
} from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { browser, renderRoute } from "./testApp";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function ruleSet(
  id: bigint,
  name: string,
  fields: MessageInitShape<typeof SavedRuleSetSchema> = {},
) {
  const weight = { kind: RuleKind.WEIGHT, weight: 20 };
  const rule = { ...weight, criterion: { case: "title" as const, value: { values: ["staff"] } } };
  return create(SavedRuleSetSchema, {
    id,
    name,
    ruleSet: { name, schemaVersion: 1, rules: [rule] },
    ...fields,
  } as MessageInitShape<typeof SavedRuleSetSchema>);
}

// A backend that keeps the Rule Sets in memory.
function backend(sets: SavedRuleSet[]) {
  return ({ service }: ConnectRouter) => {
    service(JobService, { listJobs: () => ({}) });
    service(RuleSetService, {
      listRuleSets: () => ({ ruleSets: sets }),
      createRuleSet: ({ ruleSet: body }) => {
        const created = ruleSet(9n, body?.name ?? "", { isDefault: sets.length === 0 });
        sets = [...sets, created];
        return { ruleSet: created };
      },
      deleteRuleSet: ({ id }) => {
        sets = sets.filter((set) => set.id !== id);
        return {};
      },
      setDefaultRuleSet: ({ id }) => {
        sets = sets.map((set) => ({ ...set, isDefault: set.id === id }));
        return {};
      },
    });
  };
}

const two = () => [ruleSet(1n, "Main", { isDefault: true }), ruleSet(2n, "Remote")];
const nav = () => screen.getByRole("navigation", { name: "Main" });
const row = async (name: string) => {
  const link = await screen.findByRole("link", { name });
  return link.closest("li") as HTMLElement;
};
const editor = () => screen.queryByRole("complementary", { name: "Rule Set editor" });

test("is in the main navigation and lists the Rule Sets with the default", async () => {
  renderRoute("/", backend(two()));

  fireEvent.click(within(nav()).getByRole("link", { name: "Rule Sets" }));

  expect(browser.location).toBe("/rule-sets");
  expect(screen.getByRole("heading", { level: 2, name: "Rule Sets" })).toBeDefined();
  expect((await row("Main")).textContent).toContain("default");
  expect((await row("Remote")).textContent).not.toContain("default");
  expect((await row("Remote")).textContent).toContain("1 Rule");
  expect(editor()).toBeNull();
});

test("edits a Rule Set in the editor and gives the focus back on close", async () => {
  renderRoute("/rule-sets", backend(two()));

  fireEvent.click(await screen.findByRole("link", { name: "Remote" }));

  expect(browser.location).toBe("/rule-sets?rules=2");
  expect(screen.getByLabelText<HTMLInputElement>("Name").value).toBe("Remote");
  expect(document.activeElement).toBe(editor());
  expect(screen.getByRole("link", { name: "Remote" }).getAttribute("aria-current")).toBe("true");

  fireEvent.keyDown(document, { key: "Escape" });

  expect(editor()).toBeNull();
  expect(browser.location).toBe("/rule-sets");
  expect(document.activeElement).toBe(screen.getByRole("link", { name: "Remote" }));
});

test("sets the default from the editor", async () => {
  renderRoute("/rule-sets?rules=2", backend(two()));

  fireEvent.click(await screen.findByRole("button", { name: "Set as default" }));

  await waitFor(async () => expect((await row("Remote")).textContent).toContain("default"));
  expect((await row("Main")).textContent).not.toContain("default");
});

test("shows a new user how to start, and creates the first Rule Set", async () => {
  renderRoute("/rule-sets", backend([]));

  expect(await screen.findByText("No Rule Sets yet")).toBeDefined();
  fireEvent.click(screen.getByRole("link", { name: "Create a Rule Set" }));
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "First" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect((await row("First")).textContent).toContain("default");
  await waitFor(() => expect(browser.location).toBe("/rule-sets?rules=9"));
});

test("deletes a Rule Set and moves the focus to the title", async () => {
  vi.spyOn(window, "confirm").mockReturnValue(true);
  renderRoute("/rule-sets?rules=2", backend(two()));

  fireEvent.click(await screen.findByRole("button", { name: "Delete Rule Set" }));

  const title = screen.getByRole("heading", { name: "Rule Sets" });
  await waitFor(() => expect(document.activeElement).toBe(title));
  expect(screen.queryByRole("link", { name: "Remote" })).toBeNull();
  expect(editor()).toBeNull();
});

test("offers to delete a Rule Set that does not load", async () => {
  const bad = ruleSet(3n, "Bad", { ruleSet: undefined, loadError: "unknown Rule" });
  renderRoute("/rule-sets?rules=3", backend([bad]));

  expect((await screen.findByRole("alert")).textContent).toContain("unknown Rule");
  expect(screen.getByRole("button", { name: "Delete Rule Set" })).toBeDefined();
  expect(editor()).toBeNull();
});

test("the Inbox of a user without a Rule Set points to the page", async () => {
  renderRoute("/", backend([]));

  const link = await screen.findByRole("link", { name: "Create a Rule Set" });
  expect(link.getAttribute("href")).toBe("/rule-sets");
});
