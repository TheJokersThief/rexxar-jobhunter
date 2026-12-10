import { expect, test } from "vitest";
import { themeCss } from "./themeCss";

test("gives the variables of the theme as a stylesheet", () => {
  const css = themeCss();
  expect(css).toContain("--mantine-color-anchor: var(--mantine-color-indigo-4)");
  expect(css).toContain("--mantine-h2-font-size: calc(0.875rem * var(--mantine-scale))");
  expect(css).toContain('data-mantine-color-scheme="dark"');
});
