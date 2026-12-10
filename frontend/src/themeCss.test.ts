import { expect, test } from "vitest";
import styles from "./index.css?raw";
import { themeCss } from "./themeCss";

test("gives the variables of the theme as a stylesheet", () => {
  const css = themeCss();
  expect(css).toContain("--mantine-color-anchor: var(--mantine-color-amber-4)");
  expect(css).toContain("--mantine-h2-font-size: calc(0.875rem * var(--mantine-scale))");
  expect(css).toContain('data-mantine-color-scheme="dark"');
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

test.each([
  ["--mantine-color-red-text", "#ffffff"],
  ["--mantine-color-red-outline", "#ffe3e3"],
  ["--mantine-color-orange-text", "#ffffff"],
  ["--mantine-color-orange-light-color", "#ffe8cc"],
])("%s is easy to read in light mode", (name, background) => {
  const light = themeCss().split('data-mantine-color-scheme="light"')[1]?.split("}")[0];
  const colour = light?.match(new RegExp(`${name}: (#[0-9a-f]{6})`))?.[1] ?? "";
  expect(contrast(colour, background)).toBeGreaterThanOrEqual(4.5);
});

// jsdom does no layout, so these two read the stylesheet.
test("does not fade the text of an ignored or closed Job with opacity", () => {
  expect(styles).toContain(".faded .job-title");
  expect(styles).not.toMatch(/\.faded[^{]*\{[^}]*opacity/);
});

test("does not delay a row that follows the finger", () => {
  expect(styles).not.toMatch(/\.job \{[^}]*transition/);
  expect(styles).toMatch(/\.job\.leaving \{[^}]*transition:/);
});

test("lets a long Rule chip wrap", () => {
  expect(styles).toMatch(/\.chip-label \{[^}]*white-space: normal;/);
});

test("gives each control the same focus ring", () => {
  expect(styles).toMatch(/#root :focus-visible \{\s*outline: 2px solid/);
});

// The accent as text on the page and on a row under the mouse, and as a badge.
test.each([
  [8, "#ffffff"],
  [8, "#f4f4f4"],
  [4, "#1c1c1c"],
  [4, "#363636"],
])("the accent shade %i is easy to read on %s", (shade, background) => {
  const colour = themeCss().match(
    new RegExp(`--mantine-color-amber-${shade}: (#[0-9a-f]{6})`),
  )?.[1];
  expect(contrast(colour ?? "", background)).toBeGreaterThanOrEqual(4.5);
});
