// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { Description } from "./Description";
import { Theme } from "./testApp";

afterEach(cleanup);

const show = (text: string, introLines = 0) =>
  render(<Description text={text} introLines={introLines} company="Acme" />, { wrapper: Theme });
const more = () => screen.getByRole("button", { name: "show more" });
const content = () => document.body.textContent ?? "";

test("folds the Company intro and shows the first part of the role", () => {
  show("## About\nWe are Acme.\n## The role\nBuild it.\n- Go\n- SQL\nBenefits.", 2);

  const about = document.querySelector("details");
  expect(about?.open).toBe(false);
  expect(about?.querySelector("summary")?.textContent).toBe("About Acme");
  expect(about?.textContent).toContain("We are Acme.");
  expect(about?.textContent).not.toContain("The role");
  expect(content()).toContain("Build it.");
  expect(content()).not.toContain("SQL");
  expect(more().getAttribute("aria-expanded")).toBe("false");

  fireEvent.click(more());

  const less = screen.getByRole("button", { name: "show less" });
  expect(less.getAttribute("aria-expanded")).toBe("true");
  expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["Go", "SQL"]);
  expect(content()).toContain("Benefits.");
});

test("takes the list after a first line that only introduces it", () => {
  show("You will:\n1. Plan\n2. Ship\nMore.");

  expect(document.querySelector("details")).toBeNull();
  expect(screen.getByRole("list").tagName).toBe("OL");
  expect(screen.getAllByRole("listitem")).toHaveLength(2);
  expect(content()).not.toContain("More.");
});

test("goes on after a first line that is only a code", () => {
  show("SLSQ128R18\nWe sell data tools.\nMore.");

  expect(content()).toContain("We sell data tools.");
  expect(content()).not.toContain("More.");
});

test("goes on until a sentence ends, as a posting can break one in two", () => {
  show("We sell to\nlarge teams.\nMore.");

  expect(content()).toContain("large teams.");
  expect(content()).not.toContain("More.");
});

test("shows headings as headings, and no button when all is shown", () => {
  show("## The role\n<b>raw</b>");

  expect(screen.getByRole("heading", { level: 4 }).textContent).toBe("The role");
  expect(content()).toContain("<b>raw</b>");
  expect(document.querySelector("b")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

test("keeps a line that holds a line separator", () => {
  show("Build\u2028things.");

  expect(content()).toContain("things.");
});

test("says when there is no description", () => {
  show("");

  expect(screen.getByText("No description")).toBeDefined();
});
