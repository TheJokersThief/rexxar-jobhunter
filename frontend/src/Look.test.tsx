// @vitest-environment jsdom
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import library from "./evangelion/library.css?raw";
import styles from "./evangelion/look.css?raw";
import { JobService } from "./gen/rexxar/job/v1/job_pb";
import { RuleSetService } from "./gen/rexxar/ruleset/v1/ruleset_pb";
import { renderRoute } from "./testApp";

afterEach(() => {
  vi.restoreAllMocks();
  // The look is remembered, so each test goes back to the standard one.
  const look = screen.queryByRole("combobox", { name: "Look" });
  if (look) fireEvent.change(look, { target: { value: "standard" } });
  cleanup();
  localStorage.clear();
});

const flag = { id: "a", severity: "high", reason: "Unpaid trial", evidence: "unpaid" };

function open(path = "/shortlist") {
  renderRoute(path, ({ service }) => {
    service(RuleSetService, { listRuleSets: () => ({}) });
    service(JobService, {
      listJobs: () => ({
        jobs: [{ id: 1n, title: "Platform Engineer", fit: "strong", redFlags: [flag] }],
        totalCount: 1,
      }),
    });
  });
}

const choose = (look: string) =>
  fireEvent.change(screen.getByRole("combobox", { name: "Look" }), { target: { value: look } });
const page = document.documentElement;
const colourButton = () => screen.queryByRole("button", { name: /Colour mode/ });
const note = () => screen.queryByText(/Not affiliated with Evangelion/);

test("starts with the standard look", () => {
  open();
  expect(page.dataset.look).toBeUndefined();
  expect(colourButton()).not.toBeNull();
  expect(note()).toBeNull();
});

test("turns the Evangelion look on, dark only, and remembers it", () => {
  open();
  choose("evangelion");
  expect(page.dataset.look).toBe("evangelion");
  expect(page.getAttribute("data-mantine-color-scheme")).toBe("dark");
  expect(colourButton()).toBeNull();
  expect(note()).not.toBeNull();
  expect(localStorage.getItem("rexxar.look")).toBe("evangelion");
});

test("gives the colour mode of the user back when the look goes off", () => {
  localStorage.setItem("mantine-color-scheme-value", "light");
  open();
  choose("evangelion");
  choose("standard");
  expect(page.dataset.look).toBeUndefined();
  expect(page.getAttribute("data-mantine-color-scheme")).toBe("light");
  expect(colourButton()).not.toBeNull();
});

test("loads with the remembered look", () => {
  localStorage.setItem("rexxar.look", "evangelion");
  open();
  expect(page.dataset.look).toBe("evangelion");
});

test("changes the look when localStorage is not available", () => {
  const refuse = () => {
    throw new Error("denied");
  };
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(refuse);
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(refuse);
  open();
  choose("evangelion");
  expect(page.dataset.look).toBe("evangelion");
  choose("standard");
  expect(page.dataset.look).toBeUndefined();
});

test("shows the count, the Fit and the Red Flags with the parts of the library", async () => {
  open();
  await screen.findByText("Platform Engineer");
  expect(document.querySelector(".eu-sync-part")).toBeNull();

  choose("evangelion");
  expect(document.querySelector(".eu-sync-ro")?.textContent).toBe("1jobs");
  expect(screen.getByText("● Strong fit").closest(".eu-sync-plate[data-tone=ok]")).not.toBeNull();
  expect(screen.getByText("high").closest(".eu-sync-plate[data-tone=alert]")).not.toBeNull();
});

// The Evangelion look must not change the standard one.
test("puts each rule of the look under its attribute", () => {
  const selectors = (library + styles)
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/@media[^{]*\{/g, "")
    .match(/[^{}]+(?=\{)/g);
  for (const group of selectors ?? []) {
    // The commas inside :is() do not split a selector.
    for (const selector of group.replace(/\([^()]*(\([^()]*\))?[^()]*\)/g, "").split(",")) {
      expect(selector.trim()).toMatch(/^:root\[data-look="evangelion"\]/);
    }
  }
});

// WCAG contrast of two "#rrggbb" colours.
function contrast(a: string, b: string) {
  const luminance = (hex: string) =>
    [0.2126, 0.7152, 0.0722].reduce((sum, weight, i) => {
      const v = Number.parseInt(hex.slice(1 + 2 * i, 3 + 2 * i), 16) / 255;
      return sum + weight * (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    }, 0);
  const [low = 0, high = 0] = [luminance(a), luminance(b)].sort((x, y) => x - y);
  return (high + 0.05) / (low + 0.05);
}

const colour = (name: string) =>
  (library + styles).match(new RegExp(`${name}: (#[0-9a-f]{6});`))?.[1] ?? "#000000";

test.each([
  ["--eva-ink", "--eva-bg"],
  ["--eva-ink", "--eva-hover"],
  ["--eva-muted", "--eva-bg"],
  ["--eva-muted", "--eva-hover"],
  ["--eva-accent", "--eva-bg"],
  ["--eva-accent", "--eva-hover"],
  ["--eva-red", "--eva-bg"],
  ["--eva-red", "--eva-hover"],
  ["--eva-bg", "--eva-accent"],
  ["--eva-bg", "--eva-muted"],
  ["--sy-out-ink", "--sy-out"],
])("%s is easy to read on %s", (text, background) => {
  expect(contrast(colour(text), colour(background))).toBeGreaterThanOrEqual(4.5);
});

// A Mantine Badge with color="gray" is filled, and the look gives it dark text.
test("gives the gray Badge a background that the dark text shows on", () => {
  expect(styles).toContain("--mantine-color-gray-filled: var(--eva-muted);");
});
