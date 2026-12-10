// The theme variables as one stylesheet. MantineProvider puts them in a <style>
// element, which the Content-Security-Policy of the server blocks. A
// constructed stylesheet is allowed.
import {
  convertCssVariables,
  DEFAULT_THEME,
  defaultCssVariablesResolver,
  type MantineThemeColors,
  mergeMantineTheme,
} from "@mantine/core";
import { theme } from "./theme";

// The red and orange that Mantine uses for text in light mode are too pale to
// read: below 4.5:1 on white and on their light backgrounds.
function readableText(colors: MantineThemeColors) {
  return {
    "--mantine-color-red-text": colors.red[9],
    "--mantine-color-red-outline": colors.red[9],
    "--mantine-color-orange-text": "#8f4a00",
    "--mantine-color-orange-light-color": "#8f4a00",
  };
}

export function themeCss() {
  const merged = mergeMantineTheme(DEFAULT_THEME, theme);
  const variables = defaultCssVariablesResolver(merged);
  Object.assign(variables.light, readableText(merged.colors));
  return convertCssVariables(variables, ":root");
}

export function adoptThemeCss() {
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(themeCss());
  // Adopted sheets come after the other sheets, so they replace the defaults.
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
}
